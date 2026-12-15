// Package panelcfg 解析 `mirage serve` 的 panel.yaml（严格模式，design D12/§16.2）。
package panelcfg

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/model"
)

// DefaultPath 是面板配置的默认路径。
const DefaultPath = "/etc/mirage/panel.yaml"

// Config 是 panel.yaml 的根结构。
type Config struct {
	// Listen 是面板监听地址，默认只监听本机（design D12）。
	Listen string `yaml:"listen"`
	// Title 是面板标题。
	Title string `yaml:"title"`
	// TLS 是原生 HTTPS 配置；同时配置 cert_file/key_file 时 serve 直接以 HTTPS 监听。
	TLS TLS `yaml:"tls"`
	// Core 描述要连接的内核。
	Core Core `yaml:"core"`
	// ConfigFile 是 P3 配置编辑/安全下发所需的本地 mihomo 配置信息。
	ConfigFile ConfigFile `yaml:"config"`
	// Auth 是 P6 面板鉴权配置；Enabled=false（默认）时保持开发模式。
	Auth Auth `yaml:"auth"`
	// Profiles 是 P9 订阅档案（订阅管理/节点导入导出）配置。
	Profiles Profiles `yaml:"profiles"`
	// Sync 是 O1 面板↔同步器联动配置（只读 state.json + 可选手动触发命令）。
	Sync Sync `yaml:"sync"`
}

// Sync 是面板↔同步器联动配置（design §16.15 / O1）。
type Sync struct {
	// StateDir 是同步器 state.json 所在目录（默认 /var/lib/mirage，与 sources.yaml state.dir 一致）。
	StateDir string `yaml:"state_dir"`
	// RunCommand 是面板手动触发同步的固定 argv（如 ["/home/Mirage/bin/mirage","sync","--dir",...]）；
	// 为空表示不提供手动触发（接口 501、按钮隐藏）。不接受请求参数、不经 shell。
	RunCommand []string `yaml:"run_command"`
	// Timeout 是手动同步超时（默认 120s）。
	Timeout model.Duration `yaml:"timeout"`
	// AutoInterval 是内置定时同步间隔；0（默认）关闭，>0 时要求 run_command 非空。
	AutoInterval AutoInterval `yaml:"auto_interval"`
}

// AutoInterval 是内置定时同步间隔（sync.auto_interval）。
//
// 与 model.Duration 不同，它允许显式写 0 / 0s 表示关闭（默认即 0）；正数必须是
// Go duration 字符串（如 30m、1h30m）。数字 0 也接受，其余数字/负数/非法字符串报错。
type AutoInterval time.Duration

// Duration 返回底层 time.Duration。
func (a AutoInterval) Duration() time.Duration { return time.Duration(a) }

// String 返回 Go duration 字符串形式。
func (a AutoInterval) String() string { return time.Duration(a).String() }

// UnmarshalYAML 实现 yaml.Unmarshaler（只接受 0 或正 duration 字符串）。
func (a *AutoInterval) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode {
		return fmt.Errorf("第 %d 行：sync.auto_interval 必须是时长字符串（示例：30m、0）", node.Line)
	}
	raw := strings.TrimSpace(node.Value)
	if raw == "" {
		return fmt.Errorf("第 %d 行：sync.auto_interval 不能为空", node.Line)
	}
	if node.Tag == "!!int" && raw == "0" {
		*a = 0
		return nil
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return fmt.Errorf("第 %d 行：非法时长 %q（示例：30m、0；关闭请省略或写 0）: %w", node.Line, raw, err)
	}
	if v < 0 {
		return fmt.Errorf("第 %d 行：sync.auto_interval 不能为负数，实际为 %q", node.Line, raw)
	}
	*a = AutoInterval(v)
	return nil
}

// MarshalYAML 实现 yaml.Marshaler。
func (a AutoInterval) MarshalYAML() (any, error) { return time.Duration(a).String(), nil }

// DefaultSyncStateDir 是同步器状态目录默认值（与 sources.yaml state.dir 默认一致）。
const DefaultSyncStateDir = "/var/lib/mirage"

// Validate 校验并补全同步器联动配置。
func (s *Sync) Validate() error {
	s.StateDir = strings.TrimSpace(s.StateDir)
	if s.StateDir == "" {
		s.StateDir = DefaultSyncStateDir
	}
	if !filepath.IsAbs(s.StateDir) {
		return fmt.Errorf("sync.state_dir 必须是绝对路径")
	}
	if s.Timeout <= 0 {
		s.Timeout = model.Duration(120 * time.Second)
	}
	if len(s.RunCommand) > 0 {
		for i, arg := range s.RunCommand {
			s.RunCommand[i] = strings.TrimSpace(arg)
			if s.RunCommand[i] == "" {
				return fmt.Errorf("sync.run_command 不能包含空参数")
			}
			if i == 0 && !filepath.IsAbs(s.RunCommand[i]) {
				return fmt.Errorf("sync.run_command 第一个元素必须是可执行文件的绝对路径")
			}
		}
	}
	if s.AutoInterval < 0 {
		return fmt.Errorf("sync.auto_interval 不能为负数")
	}
	if s.AutoInterval > 0 && len(s.RunCommand) == 0 {
		return fmt.Errorf("sync.auto_interval > 0 时必须配置 sync.run_command（内置定时同步复用该固定命令）")
	}
	return nil
}

// TLS 是面板原生 HTTPS 配置（严格模式：cert_file/key_file 必须同时配置且为绝对路径）。
type TLS struct {
	// CertFile 是 PEM 证书链文件（绝对路径）。
	CertFile string `yaml:"cert_file"`
	// KeyFile 是 PEM 私钥文件（绝对路径，建议 0600）。
	KeyFile string `yaml:"key_file"`
}

// Enabled 表示是否启用原生 HTTPS。
func (t TLS) Enabled() bool { return t.CertFile != "" || t.KeyFile != "" }

// Validate 校验并规范化 TLS 配置。
func (t *TLS) Validate() error {
	t.CertFile = strings.TrimSpace(t.CertFile)
	t.KeyFile = strings.TrimSpace(t.KeyFile)
	switch {
	case t.CertFile == "" && t.KeyFile == "":
		return nil
	case t.CertFile == "":
		return fmt.Errorf("tls.cert_file 与 tls.key_file 必须同时配置（当前缺少 tls.cert_file）")
	case t.KeyFile == "":
		return fmt.Errorf("tls.cert_file 与 tls.key_file 必须同时配置（当前缺少 tls.key_file）")
	}
	if !filepath.IsAbs(t.CertFile) {
		return fmt.Errorf("tls.cert_file 必须是绝对路径")
	}
	if !filepath.IsAbs(t.KeyFile) {
		return fmt.Errorf("tls.key_file 必须是绝对路径")
	}
	return nil
}

// Profiles 是订阅档案配置（design §16.12）。
type Profiles struct {
	// Dir 是订阅档案目录（0700，内部文件 0600）；为空时使用默认值。
	Dir string `yaml:"dir"`
	// Disabled 关闭订阅管理（serve 返回 501）。
	Disabled bool `yaml:"disabled"`
}

// DefaultProfilesDir 是订阅档案默认目录。
const DefaultProfilesDir = "/var/lib/mirage/panel-profiles"

// Enabled 表示是否启用订阅管理。
func (p Profiles) Enabled() bool { return !p.Disabled }

// Validate 校验并补全订阅档案配置。
func (p *Profiles) Validate() error {
	if p.Disabled {
		return nil
	}
	p.Dir = strings.TrimSpace(p.Dir)
	if p.Dir == "" {
		p.Dir = DefaultProfilesDir
	}
	if !filepath.IsAbs(p.Dir) {
		return fmt.Errorf("profiles.dir 必须是绝对路径")
	}
	return nil
}

// Auth 是面板鉴权配置（design §16.10）。
type Auth struct {
	// Enabled 开启后所有 /api/v1/* 需要登录（auth.login/session 除外）。
	Enabled bool `yaml:"enabled"`
	// File 是用户文件路径（0600，含 argon2id PHC 哈希）。
	File string `yaml:"file"`
	// SessionTTL 是会话有效期，默认 12h。
	SessionTTL model.Duration `yaml:"session_ttl"`
	// CookieSecure 在原生 HTTPS（tls.*）或 HTTPS 反代后应置 true；
	// 启用 tls 且 auth.enabled=true 时必须为 true（否则启动报配置错误）。
	CookieSecure bool `yaml:"cookie_secure"`
	// TOTP 开启后，用户文件配置了 totp_secret 的账号登录需要动态码。
	TOTP bool `yaml:"totp"`
}

// ConfigFile 描述面板可编辑的 mihomo live 配置与校验/备份参数（design §16.5）。
type ConfigFile struct {
	// LivePath 是 mihomo live 配置路径；为空表示未启用面板配置编辑。
	LivePath string `yaml:"live_path"`
	// Binary 是 mihomo 二进制（用于 -t 校验）。
	Binary string `yaml:"binary"`
	// WorkDir 是 mihomo 工作目录（-d，决定 geoip.dat 等相对资源）。
	WorkDir string `yaml:"workdir"`
	// Group 是 live 文件的属组（通常 mihomo）。
	Group string `yaml:"group"`
	// HistoryDir 保存备份与 audit.jsonl。
	HistoryDir string `yaml:"history_dir"`
	// ValidateTimeout 是 `mihomo -t` / `xray run -test` 的超时。
	ValidateTimeout model.Duration `yaml:"validate_timeout"`
	// RestartArgv 是 Xray 配置下发后重启内核的命令（默认 systemctl restart xray）。
	RestartArgv []string `yaml:"restart_argv"`
	// RestartTimeout 是重启命令超时（默认 30s）。
	RestartTimeout model.Duration `yaml:"restart_timeout"`
}

// Enabled 表示是否启用面板配置编辑。
func (c ConfigFile) Enabled() bool { return strings.TrimSpace(c.LivePath) != "" }

// Core 是内核连接配置。
type Core struct {
	// Kind 为 mock / mihomo / xray（xray 在 P4 提供）。
	Kind string `yaml:"kind"`
	// Controller 是内核控制接口地址（mihomo: http://127.0.0.1:9091）。
	Controller string `yaml:"controller"`
	// Secret 是 controller 的 Bearer secret。
	Secret string `yaml:"secret"`
	// API 是 Xray gRPC API 地址（xray 模式，默认 127.0.0.1:10085）。
	API string `yaml:"api"`
	// Timeout 是单次请求超时。
	Timeout model.Duration `yaml:"timeout"`
}

// Default 返回默认配置。
func Default() Config {
	return Config{
		Listen: "127.0.0.1:8081",
		Title:  "Mirage",
		Core: Core{
			Kind:    "mock",
			Timeout: model.Duration(0),
		},
	}
}

// Load 读取并校验 panel.yaml；文件不存在时返回默认配置。
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("读取面板配置 %s: %w", path, err)
	}
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("解析面板配置 %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("面板配置 %s: %w", path, err)
	}
	return cfg, nil
}

// Validate 校验配置并补默认值。
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Listen) == "" {
		c.Listen = Default().Listen
	}
	if strings.TrimSpace(c.Title) == "" {
		c.Title = Default().Title
	}
	c.Core.Kind = strings.ToLower(strings.TrimSpace(c.Core.Kind))
	switch c.Core.Kind {
	case "xray":
		if strings.TrimSpace(c.ConfigFile.Binary) == "" {
			c.ConfigFile.Binary = "xray"
		}
	}
	if err := c.ConfigFile.Validate(); err != nil {
		return err
	}
	if err := c.TLS.Validate(); err != nil {
		return err
	}
	if err := c.Auth.Validate(); err != nil {
		return err
	}
	if c.TLS.Enabled() && c.Auth.Enabled && !c.Auth.CookieSecure {
		return fmt.Errorf("启用 tls 且 auth.enabled=true 时必须设置 auth.cookie_secure=true（原生 HTTPS 下会话 Cookie 必须带 Secure）")
	}
	if err := c.Profiles.Validate(); err != nil {
		return err
	}
	if err := c.Sync.Validate(); err != nil {
		return err
	}
	switch c.Core.Kind {
	case "mock":
		return nil
	case "xray":
		if strings.TrimSpace(c.Core.API) == "" {
			c.Core.API = "127.0.0.1:10085"
		}
		if !strings.Contains(c.Core.API, ":") {
			return fmt.Errorf("core.api 必须是 host:port（如 127.0.0.1:10085）")
		}
		return nil
	case "mihomo":
		if strings.TrimSpace(c.Core.Controller) == "" {
			return fmt.Errorf("core.kind=mihomo 时必须提供 core.controller")
		}
		u, err := url.Parse(c.Core.Controller)
		if err != nil || u.Host == "" {
			return fmt.Errorf("core.controller 不是合法 URL")
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("core.controller 仅支持 http/https")
		}
	default:
		return fmt.Errorf("不支持的 core.kind %q（可选 mock/mihomo/xray）", c.Core.Kind)
	}
	return nil
}

// Validate 校验并补全配置编辑字段默认值。
func (c *ConfigFile) Validate() error {
	c.LivePath = strings.TrimSpace(c.LivePath)
	if c.LivePath == "" {
		// xray 模式可能需要 binary 读取版本；LivePath 为空时保留 binary，其余清空。
		c.Binary = strings.TrimSpace(c.Binary)
		c.WorkDir, c.Group, c.HistoryDir = "", "", ""
		c.ValidateTimeout = 0
		c.RestartArgv, c.RestartTimeout = nil, 0
		return nil
	}
	if !filepath.IsAbs(c.LivePath) {
		return fmt.Errorf("config.live_path 必须是绝对路径")
	}
	if strings.TrimSpace(c.Binary) == "" {
		c.Binary = "mihomo"
	}
	if strings.TrimSpace(c.WorkDir) == "" {
		c.WorkDir = filepath.Dir(c.LivePath)
	}
	if strings.TrimSpace(c.HistoryDir) == "" {
		c.HistoryDir = "/var/lib/mirage/panel-history"
	}
	if !filepath.IsAbs(c.HistoryDir) {
		return fmt.Errorf("config.history_dir 必须是绝对路径")
	}
	if c.ValidateTimeout <= 0 {
		c.ValidateTimeout = model.Duration(10 * time.Second)
	}
	if len(c.RestartArgv) == 0 {
		c.RestartArgv = []string{"systemctl", "restart", "xray"}
	}
	for _, arg := range c.RestartArgv {
		if strings.TrimSpace(arg) == "" {
			return fmt.Errorf("config.restart_argv 不能包含空参数")
		}
	}
	if c.RestartTimeout <= 0 {
		c.RestartTimeout = model.Duration(30 * time.Second)
	}
	return nil
}

// Validate 校验鉴权配置并补默认值。
func (a *Auth) Validate() error {
	if !a.Enabled {
		return nil
	}
	a.File = strings.TrimSpace(a.File)
	if a.File == "" {
		return fmt.Errorf("auth.enabled=true 时必须配置 auth.file")
	}
	if !filepath.IsAbs(a.File) {
		return fmt.Errorf("auth.file 必须是绝对路径")
	}
	if a.SessionTTL <= 0 {
		a.SessionTTL = model.Duration(12 * time.Hour)
	}
	return nil
}

// TimeoutOr 返回配置的超时，0 时使用 fallback。
func (c Core) TimeoutOr(fallback model.Duration) model.Duration {
	if c.Timeout <= 0 {
		return fallback
	}
	return c.Timeout
}
