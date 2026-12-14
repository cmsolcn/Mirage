// Package panel 是 `mirage serve` 的宿主：组装 core、server 与 HTTP 服务（design §16.2）。
package panel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/audit"
	"github.com/cmsolcn/mirage/internal/panel/configstore"
	"github.com/cmsolcn/mirage/internal/panel/core"
	"github.com/cmsolcn/mirage/internal/panel/profiles"
	"github.com/cmsolcn/mirage/internal/panel/server"
	"github.com/cmsolcn/mirage/internal/panel/syncview"
)

// Options 是 panel 构造参数。
type Options struct {
	// Listen 是监听地址，例如 127.0.0.1:8081。
	Listen string
	// Title 是面板标题。
	Title string
	// Core 是内核适配器。
	Core core.Core
	// Logger 是日志器。
	Logger *slog.Logger
	// ConfigStore 是配置编辑仓库（P3）；nil 时配置编辑不可用。
	ConfigStore configstore.Store
	// ProfileStore 是订阅档案仓库（P9）；nil 时订阅管理接口返回 501。
	ProfileStore profiles.Store
	// Middleware 是最外层 HTTP 中间件（P6 鉴权）；nil 时原样透传。
	Middleware func(http.Handler) http.Handler
	// Panel 是面板自身构建/运行信息（设置页展示）。
	Panel server.PanelInfo
	// Sync 是同步器联动视图（O1：读取 state.json + 可选手动触发）；nil 时同步接口返回不可用/501。
	Sync *syncview.View
	// Audit 是写操作审计日志（O4/F5）；nil 时仅内存保留。
	Audit *audit.Log
}

// App 是面板进程。
type App struct {
	listen string
	srv    *server.Server
	http   *http.Server
}

// New 创建面板。
func New(opts Options) (*App, error) {
	if opts.Core == nil {
		return nil, fmt.Errorf("缺少内核适配器")
	}
	if opts.Listen == "" {
		return nil, fmt.Errorf("缺少监听地址")
	}
	srv := server.New(server.Options{
		Core:         opts.Core,
		Title:        opts.Title,
		Logger:       opts.Logger,
		ConfigStore:  opts.ConfigStore,
		ProfileStore: opts.ProfileStore,
		Panel:        opts.Panel,
		Sync:         opts.Sync,
		Audit:        opts.Audit,
	})
	handler := srv.Handler()
	if opts.Middleware != nil {
		handler = opts.Middleware(handler)
	}
	return &App{
		listen: opts.Listen,
		srv:    srv,
		http: &http.Server{
			Addr:              opts.Listen,
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
			BaseContext:       func(net.Listener) context.Context { return context.Background() },
		},
	}, nil
}

// Handler 返回 HTTP 处理器（测试用）。
func (a *App) Handler() http.Handler { return a.http.Handler }

// Addr 返回实际监听地址（监听成功后可用）。
func (a *App) Addr() string {
	if a.http.Addr != "" {
		return a.http.Addr
	}
	return a.listen
}

// Run 启动服务并阻塞到 ctx 取消；优雅关闭后返回 nil。
func (a *App) Run(ctx context.Context) error {
	a.srv.Start(ctx)
	defer a.srv.Close()

	ln, err := net.Listen("tcp", a.listen)
	if err != nil {
		return fmt.Errorf("监听 %s: %w", a.listen, err)
	}
	a.http.Addr = ln.Addr().String()

	errCh := make(chan error, 1)
	go func() {
		errCh <- a.http.Serve(ln)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = a.http.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
