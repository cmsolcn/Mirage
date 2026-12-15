package cli

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"net/http"

	"github.com/cmsolcn/mirage/internal/deploy"
	"github.com/cmsolcn/mirage/internal/log"
	"github.com/cmsolcn/mirage/internal/model"
	"github.com/cmsolcn/mirage/internal/panel"
	"github.com/cmsolcn/mirage/internal/panel/adapters/mihomo"
	"github.com/cmsolcn/mirage/internal/panel/adapters/xray"
	"github.com/cmsolcn/mirage/internal/panel/audit"
	"github.com/cmsolcn/mirage/internal/panel/auth"
	"github.com/cmsolcn/mirage/internal/panel/configstore"
	"github.com/cmsolcn/mirage/internal/panel/core"
	"github.com/cmsolcn/mirage/internal/panel/mock"
	"github.com/cmsolcn/mirage/internal/panel/panelcfg"
	"github.com/cmsolcn/mirage/internal/panel/profiles"
	"github.com/cmsolcn/mirage/internal/panel/server"
	"github.com/cmsolcn/mirage/internal/panel/syncview"
	"github.com/cmsolcn/mirage/internal/version"
)

// runServe 启动自研管理面板（阶段二，design D12/§16）。
//
// 默认只监听 127.0.0.1:8081；启用鉴权（panel.yaml auth）后可对可信网络开放。
func runServe(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	listen := fs.String("listen", "", "监听地址（默认取 panel.yaml，缺省 127.0.0.1:8081）")
	cfgPath := fs.String("panel-config", panelcfg.DefaultPath, "panel.yaml 路径（不存在时用默认配置）")
	mockCore := fs.Bool("mock-core", false, "使用假内核（开发/演示，不连接真实 mihomo）")
	mockConns := fs.Int("mock-connections", 2, "假内核连接数（配合 --mock-core，用于压力/预算验证）")
	hashPassword := fs.Bool("hash-password", false, "从 stdin 读取密码并输出 argon2id PHC 哈希后退出")
	pprofEnabled := fs.Bool("pprof", false, "在 127.0.0.1:6060 暴露 net/http/pprof（仅本机，压测/soak 用）")
	verbose := fs.Bool("verbose", false, "输出调试日志")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	if *hashPassword {
		password, err := readPassword(stdin)
		if err != nil {
			fmt.Fprintln(stderr, "mirage:", err)
			return ExitUsage
		}
		hash, err := auth.HashPassword(password)
		if err != nil {
			fmt.Fprintln(stderr, "mirage:", err)
			return ExitSoftware
		}
		fmt.Fprintln(stdout, hash)
		return ExitOK
	}

	logger := log.New(stderr, *verbose)
	if *pprofEnabled {
		go func() {
			logger.Info("pprof 已启用", "listen", "127.0.0.1:6060")
			if err := http.ListenAndServe("127.0.0.1:6060", nil); err != nil {
				logger.Warn("pprof 服务退出", "error", err)
			}
		}()
	}
	cfg, err := panelcfg.Load(*cfgPath)
	if err != nil {
		logger.Error("加载面板配置失败", "error", err)
		return ExitConfig
	}
	if *listen != "" {
		cfg.Listen = *listen
	}
	if *mockCore {
		cfg.Core.Kind = "mock"
	}

	// 原生 HTTPS：启动时加载证书；缺失/不可读/无效属于配置类错误，启动即失败（退出码 78）。
	var tlsCert *tls.Certificate
	if cfg.TLS.Enabled() {
		cert, err := tls.LoadX509KeyPair(cfg.TLS.CertFile, cfg.TLS.KeyFile)
		if err != nil {
			logger.Error("加载 TLS 证书失败", "cert_file", cfg.TLS.CertFile, "key_file", cfg.TLS.KeyFile, "error", err)
			return ExitConfig
		}
		tlsCert = &cert
	}

	var apiCore core.Core
	switch cfg.Core.Kind {
	case "mock":
		apiCore = mock.NewWithOptions(mock.Options{Connections: *mockConns})
	case "mihomo":
		timeout := time.Duration(cfg.Core.TimeoutOr(model.Duration(10 * time.Second)))
		adapter, err := mihomo.New(mihomo.Options{
			Controller: cfg.Core.Controller,
			Secret:     cfg.Core.Secret,
			Timeout:    timeout,
		})
		if err != nil {
			logger.Error("初始化 mihomo 适配器失败", "error", err)
			return ExitConfig
		}
		apiCore = adapter
	case "xray":
		timeout := time.Duration(cfg.Core.TimeoutOr(model.Duration(3 * time.Second)))
		adapter, err := xray.New(xray.Options{
			APIAddr:    cfg.Core.API,
			Binary:     cfg.ConfigFile.Binary,
			ConfigPath: cfg.ConfigFile.LivePath,
			Timeout:    timeout,
		})
		if err != nil {
			if errors.Is(err, xray.ErrNotCompiled) {
				logger.Error("当前二进制未包含 Xray 支持", "hint", "使用 `make build-xray`（-tags xray）重新构建")
				return ExitConfig
			}
			logger.Error("初始化 Xray 适配器失败", "error", err)
			return ExitConfig
		}
		apiCore = adapter
	default:
		logger.Error("不支持的 core.kind（支持 mock/mihomo/xray）", "kind", cfg.Core.Kind)
		return ExitConfig
	}
	defer func() { _ = apiCore.Close() }()

	var middleware func(http.Handler) http.Handler
	if cfg.Auth.Enabled {
		users, err := auth.LoadUsers(cfg.Auth.File)
		if err != nil {
			logger.Error("加载面板用户文件失败", "error", err)
			return ExitConfig
		}
		guard := auth.NewGuard(auth.GuardConfig{
			Users:        users,
			SessionTTL:   time.Duration(cfg.Auth.SessionTTL),
			TOTP:         cfg.Auth.TOTP,
			CookieSecure: cfg.Auth.CookieSecure,
			Logger:       logger,
		})
		middleware = guard.Middleware
		logger.Warn("面板鉴权已启用", "users", len(users), "totp", cfg.Auth.TOTP)
	} else {
		logger.Warn("面板鉴权未启用（auth.enabled=false）：仅建议监听 127.0.0.1")
	}

	auditPath := ""
	if cfg.ConfigFile.HistoryDir != "" {
		auditPath = filepath.Join(cfg.ConfigFile.HistoryDir, "actions.jsonl")
	}
	auditLog := audit.New(auditPath, logger)

	syncView := syncview.New(cfg.Sync.StateDir, cfg.Sync.RunCommand, time.Duration(cfg.Sync.Timeout), logger)
	if len(cfg.Sync.RunCommand) > 0 {
		logger.Info("手动同步已启用", "state_dir", cfg.Sync.StateDir)
	}
	autoInterval := cfg.Sync.AutoInterval.Duration()
	if autoInterval > 0 {
		logger.Info("内置定时同步已启用", "interval", autoInterval.String(), "state_dir", cfg.Sync.StateDir)
	}

	extraNodesFile := ""
	if cfg.Sync.StateDir != "" && cfg.Profiles.Enabled() {
		if _, isMock := apiCore.(*mock.Core); !isMock {
			extraNodesFile = filepath.Join(cfg.Sync.StateDir, "panel-extra-nodes.yaml")
		}
	}

	app, err := panel.New(panel.Options{
		Listen:       cfg.Listen,
		TLS:          tlsCert,
		Title:        cfg.Title,
		Core:         apiCore,
		Logger:       logger,
		ConfigStore:  buildConfigStore(cfg, apiCore, logger),
		ProfileStore: buildProfileStore(cfg, apiCore, logger),
		Middleware:   middleware,
		Panel: server.PanelInfo{
			Version:     version.Version,
			Commit:      version.Commit,
			StartedAt:   time.Now(),
			AuthEnabled: cfg.Auth.Enabled,
			TOTPEnabled: cfg.Auth.TOTP,
		},
		Sync:              syncView,
		Audit:             auditLog,
		ExtraNodesFile:    extraNodesFile,
		ExtraManifestFile: extraManifestPath(extraNodesFile),
	})
	if err != nil {
		logger.Error("初始化面板失败", "error", err)
		return ExitSoftware
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var schedulerDone <-chan struct{}
	if autoInterval > 0 {
		schedulerDone = syncView.StartScheduler(ctx, autoInterval)
	}
	scheme := "http"
	if tlsCert != nil {
		scheme = "https"
		logger.Info("原生 HTTPS 已启用", "cert_file", cfg.TLS.CertFile, "key_file", cfg.TLS.KeyFile)
	}
	logger.Info("面板启动", "listen", cfg.Listen, "core", cfg.Core.Kind, "scheme", scheme)
	runErr := app.Run(ctx)
	// 停止时先取消上下文（若由监听失败提前返回），再等待内置调度器退出，避免留下在途同步。
	stop()
	if schedulerDone != nil {
		<-schedulerDone
	}
	if runErr != nil {
		logger.Error("面板运行失败", "error", runErr)
		return ExitIOErr
	}
	logger.Info("面板已停止", "scheme", scheme)
	return ExitOK
}

// extraManifestPath 返回面板额外节点 manifest 路径；未启用时返回空。
func extraManifestPath(extraNodesFile string) string {
	if strings.TrimSpace(extraNodesFile) == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(extraNodesFile), "panel-extra-manifest.json")
}

// buildProfileStore 按运行模式装配订阅档案仓库（design §16.12）：
// mock 模式使用内存仓库；真实模式使用文件仓库（目录默认 /var/lib/mirage/panel-profiles）。
func buildProfileStore(cfg panelcfg.Config, apiCore core.Core, logger *slog.Logger) profiles.Store {
	if _, ok := apiCore.(*mock.Core); ok {
		return profiles.NewMock()
	}
	if !cfg.Profiles.Enabled() {
		return nil
	}
	store, err := profiles.NewFileStore(cfg.Profiles.Dir)
	if err != nil {
		logger.Warn("订阅档案不可用，已禁用订阅管理", "dir", cfg.Profiles.Dir, "error", err)
		return nil
	}
	logger.Info("订阅档案已启用", "dir", cfg.Profiles.Dir)
	return store
}

// readPassword 从 stdin 读取一行密码（避免出现在命令行/进程参数中）。
func readPassword(stdin io.Reader) (string, error) {
	if stdin == nil {
		return "", errors.New("需要从 stdin 读取密码")
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("读取密码: %w", err)
	}
	password := strings.TrimRight(line, "\r\n")
	if password == "" {
		return "", errors.New("密码不能为空")
	}
	return password, nil
}

// buildConfigStore 按运行模式装配配置仓库（design §16.5）：
// mock 模式使用内存 Store；真实 mihomo 模式在配置了 config.live_path 时启用文件 Store。
func buildConfigStore(cfg panelcfg.Config, apiCore core.Core, logger *slog.Logger) configstore.Store {
	if _, ok := apiCore.(*mock.Core); ok {
		return configstore.NewMockStore()
	}
	if !cfg.ConfigFile.Enabled() {
		return nil
	}
	if cfg.Core.Kind == "xray" {
		apiAddr := cfg.Core.API
		return configstore.NewXrayStore(configstore.XrayStoreOptions{
			LivePath:        cfg.ConfigFile.LivePath,
			Binary:          cfg.ConfigFile.Binary,
			Group:           cfg.ConfigFile.Group,
			HistoryDir:      cfg.ConfigFile.HistoryDir,
			ValidateTimeout: time.Duration(cfg.ConfigFile.ValidateTimeout),
			RestartArgv:     cfg.ConfigFile.RestartArgv,
			RestartTimeout:  time.Duration(cfg.ConfigFile.RestartTimeout),
			Probe: func(ctx context.Context) error {
				return xray.Probe(ctx, apiAddr)
			},
			Logger: logger,
		})
	}
	store := &configstore.FileStore{
		LivePath:        cfg.ConfigFile.LivePath,
		Binary:          cfg.ConfigFile.Binary,
		WorkDir:         cfg.ConfigFile.WorkDir,
		Group:           cfg.ConfigFile.Group,
		HistoryDir:      cfg.ConfigFile.HistoryDir,
		ValidateTimeout: time.Duration(cfg.ConfigFile.ValidateTimeout),
		Logger:          logger,
	}
	if _, ok := apiCore.(*mihomo.Adapter); ok {
		store.Controller = deploy.NewController(cfg.Core.Controller, cfg.Core.Secret, nil,
			time.Duration(cfg.Core.TimeoutOr(model.Duration(10*time.Second))))
	}
	return store
}

// 编译期断言：mihomo/mock 都实现 core.Core（防止接口漂移）。
var (
	_ core.Core = (*mihomo.Adapter)(nil)
	_ core.Core = (*mock.Core)(nil)
)
