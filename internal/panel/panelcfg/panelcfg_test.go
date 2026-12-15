package panelcfg

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/model"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "panel.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入配置: %v", err)
	}
	return path
}

func TestLoadMissingUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "absent.yaml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != "127.0.0.1:8081" || cfg.Core.Kind != "mock" {
		t.Errorf("默认配置 = %+v", cfg)
	}
}

func TestLoadMihomo(t *testing.T) {
	path := writeConfig(t, `listen: 127.0.0.1:18081
title: 测试面板
core:
  kind: mihomo
  controller: http://127.0.0.1:9091
  secret: test-secret
  timeout: 5s
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != "127.0.0.1:18081" || cfg.Title != "测试面板" || cfg.Core.Kind != "mihomo" {
		t.Errorf("配置 = %+v", cfg)
	}
	if cfg.Core.TimeoutOr(0).String() != "5s" {
		t.Errorf("timeout = %v", cfg.Core.Timeout)
	}
}

func TestLoadRejects(t *testing.T) {
	cases := map[string]string{
		"未知字段":         "listen: 127.0.0.1:1\nunknown: true\n",
		"xray api 非法":  "core:\n  kind: xray\n  api: no-port\n",
		"缺 controller": "core:\n  kind: mihomo\n",
		"非法 URL":       "core:\n  kind: mihomo\n  controller: not-a-url\n",
		"未知 kind":      "core:\n  kind: clash\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(writeConfig(t, content)); err == nil {
				t.Fatal("期望报错，得到 nil")
			}
		})
	}
}

func TestConfigFileDefaults(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	path := filepath.Join(dir, "panel.yaml")
	body := "listen: 127.0.0.1:8081\ncore:\n  kind: mihomo\n  controller: http://127.0.0.1:9091\nconfig:\n  live_path: " + live + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("写 panel.yaml: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.ConfigFile.Enabled() {
		t.Fatalf("ConfigFile 未启用")
	}
	if cfg.ConfigFile.Binary != "mihomo" {
		t.Fatalf("binary 默认值 = %q", cfg.ConfigFile.Binary)
	}
	if cfg.ConfigFile.WorkDir != dir {
		t.Fatalf("workdir 默认值 = %q, want %q", cfg.ConfigFile.WorkDir, dir)
	}
	if cfg.ConfigFile.HistoryDir != "/var/lib/mirage/panel-history" {
		t.Fatalf("history 默认值 = %q", cfg.ConfigFile.HistoryDir)
	}
	if time.Duration(cfg.ConfigFile.ValidateTimeout) != 10*time.Second {
		t.Fatalf("validate_timeout 默认值 = %v", cfg.ConfigFile.ValidateTimeout)
	}
}

func TestConfigFileValidation(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"live_path 相对路径", "config:\n  live_path: config.yaml\n"},
		{"history_dir 相对路径", "config:\n  live_path: /etc/mihomo/config.yaml\n  history_dir: history\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "panel.yaml")
			body := "core:\n  kind: mock\n" + tc.body
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatalf("写 panel.yaml: %v", err)
			}
			if _, err := Load(path); err == nil {
				t.Fatalf("期望校验失败")
			}
		})
	}
}

func TestLoadXray(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "panel.yaml")
	body := "core:\n  kind: xray\nconfig:\n  live_path: " + filepath.Join(dir, "config.json") + "\n  binary: /usr/local/bin/xray\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("写 panel.yaml: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Core.Kind != "xray" || cfg.Core.API != "127.0.0.1:10085" {
		t.Fatalf("xray 配置 = %+v", cfg.Core)
	}
	body2 := "core:\n  kind: xray\n  api: 127.0.0.1:12345\n"
	path2 := filepath.Join(dir, "panel2.yaml")
	if err := os.WriteFile(path2, []byte(body2), 0o600); err != nil {
		t.Fatalf("写 panel.yaml: %v", err)
	}
	cfg2, err := Load(path2)
	if err != nil {
		t.Fatalf("Load2: %v", err)
	}
	if cfg2.Core.API != "127.0.0.1:12345" {
		t.Fatalf("API = %q", cfg2.Core.API)
	}
}

func TestLoadXrayConfigDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "panel.yaml")
	body := "core:\n  kind: xray\nconfig:\n  live_path: " + filepath.Join(dir, "config.json") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("写 panel.yaml: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ConfigFile.Binary != "xray" {
		t.Fatalf("xray binary 默认值 = %q，期望 xray", cfg.ConfigFile.Binary)
	}
	if len(cfg.ConfigFile.RestartArgv) != 3 || cfg.ConfigFile.RestartArgv[0] != "systemctl" {
		t.Fatalf("restart_argv 默认值异常: %v", cfg.ConfigFile.RestartArgv)
	}
	if time.Duration(cfg.ConfigFile.RestartTimeout) != 30*time.Second {
		t.Fatalf("restart_timeout 默认值 = %v，期望 30s", time.Duration(cfg.ConfigFile.RestartTimeout))
	}
	if cfg.Core.API != "127.0.0.1:10085" {
		t.Fatalf("core.api 默认值 = %q", cfg.Core.API)
	}
}

func TestAuthDefaults(t *testing.T) {
	cfg := Config{Core: Core{Kind: "mock"}, Auth: Auth{Enabled: true, File: "/etc/mirage/panel-users.yaml"}}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Auth.SessionTTL != model.Duration(12*time.Hour) {
		t.Fatalf("session_ttl 默认应为 12h: %v", cfg.Auth.SessionTTL)
	}
}

func TestAuthValidation(t *testing.T) {
	cases := []Config{
		{Core: Core{Kind: "mock"}, Auth: Auth{Enabled: true}},
		{Core: Core{Kind: "mock"}, Auth: Auth{Enabled: true, File: "relative.yaml"}},
	}
	for i := range cases {
		if err := cases[i].Validate(); err == nil {
			t.Fatalf("用例 %d 应校验失败", i)
		}
	}
}

func TestSyncDefaults(t *testing.T) {
	cfg, err := Load(writeConfig(t, "listen: 127.0.0.1:18081\ncore:\n  kind: mock\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sync.StateDir != DefaultSyncStateDir {
		t.Errorf("sync.state_dir 默认 = %q，期望 %q", cfg.Sync.StateDir, DefaultSyncStateDir)
	}
	if cfg.Sync.Timeout != model.Duration(120*time.Second) {
		t.Errorf("sync.timeout 默认 = %v，期望 120s", time.Duration(cfg.Sync.Timeout))
	}
	if len(cfg.Sync.RunCommand) != 0 {
		t.Errorf("默认不应配置 run_command: %v", cfg.Sync.RunCommand)
	}
}

func TestSyncCustom(t *testing.T) {
	cfg, err := Load(writeConfig(t, `listen: 127.0.0.1:18081
core:
  kind: mock
sync:
  state_dir: /tmp/sync-state
  run_command: ["/usr/local/bin/mirage", "sync", "--dir", "/etc/mirage"]
  timeout: 45s
`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sync.StateDir != "/tmp/sync-state" {
		t.Errorf("state_dir = %q", cfg.Sync.StateDir)
	}
	if len(cfg.Sync.RunCommand) != 4 || cfg.Sync.RunCommand[0] != "/usr/local/bin/mirage" {
		t.Errorf("run_command = %v", cfg.Sync.RunCommand)
	}
	if cfg.Sync.Timeout != model.Duration(45*time.Second) {
		t.Errorf("timeout = %v", time.Duration(cfg.Sync.Timeout))
	}
}

func TestSyncValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		want string
	}{
		{"relative state dir", "core:\n  kind: mock\nsync:\n  state_dir: state\n", "sync.state_dir"},
		{"relative run command", "core:\n  kind: mock\nsync:\n  run_command: [\"mirage\", \"sync\"]\n", "绝对路径"},
		{"empty run arg", "core:\n  kind: mock\nsync:\n  run_command: [\"/usr/bin/mirage\", \"\"]\n", "空参数"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(writeConfig(t, tc.yaml)); err == nil || !contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v，期望包含 %q", err, tc.want)
			}
		})
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestTLSConfigValid(t *testing.T) {
	dir := t.TempDir()
	cert := filepath.Join(dir, "tls", "panel.crt")
	key := filepath.Join(dir, "tls", "panel.key")
	cfg, err := Load(writeConfig(t, "listen: 0.0.0.0:8443\ncore:\n  kind: mock\ntls:\n  cert_file: "+cert+"\n  key_file: "+key+"\nauth:\n  enabled: true\n  file: "+filepath.Join(dir, "panel-users.yaml")+"\n  cookie_secure: true\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.TLS.Enabled() || cfg.TLS.CertFile != cert || cfg.TLS.KeyFile != key {
		t.Fatalf("tls 配置 = %+v", cfg.TLS)
	}
	if !cfg.Auth.CookieSecure {
		t.Fatalf("cookie_secure 应为 true")
	}
}

func TestTLSValidationErrors(t *testing.T) {
	dir := t.TempDir()
	abs := func(name string) string { return filepath.Join(dir, name) }
	cases := []struct {
		name string
		yaml string
		want string
	}{
		{"relative cert", "core:\n  kind: mock\ntls:\n  cert_file: tls/panel.crt\n  key_file: " + abs("k.pem") + "\n", "tls.cert_file 必须是绝对路径"},
		{"relative key", "core:\n  kind: mock\ntls:\n  cert_file: " + abs("c.pem") + "\n  key_file: tls/panel.key\n", "tls.key_file 必须是绝对路径"},
		{"only cert", "core:\n  kind: mock\ntls:\n  cert_file: " + abs("c.pem") + "\n", "必须同时配置"},
		{"only key", "core:\n  kind: mock\ntls:\n  key_file: " + abs("k.pem") + "\n", "必须同时配置"},
		{"unknown tls field", "core:\n  kind: mock\ntls:\n  cert_file: " + abs("c.pem") + "\n  key_file: " + abs("k.pem") + "\n  extra: 1\n", "解析面板配置"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(writeConfig(t, tc.yaml)); err == nil || !contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v，期望包含 %q", err, tc.want)
			}
		})
	}
}

func TestTLSAuthRequiresCookieSecure(t *testing.T) {
	dir := t.TempDir()
	cert, key := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	users := filepath.Join(dir, "panel-users.yaml")
	base := "core:\n  kind: mock\ntls:\n  cert_file: " + cert + "\n  key_file: " + key + "\nauth:\n  enabled: true\n  file: " + users + "\n"
	if _, err := Load(writeConfig(t, base)); err == nil || !contains(err.Error(), "cookie_secure") {
		t.Fatalf("TLS+auth+cookie_secure=false 应报错，得到 %v", err)
	}
	if _, err := Load(writeConfig(t, base+"  cookie_secure: true\n")); err != nil {
		t.Fatalf("TLS+auth+cookie_secure=true 应通过: %v", err)
	}
	// 无 TLS 时保持旧行为：auth 开启但 cookie_secure=false 仍可加载（本机/外部反代场景）。
	noTLS := "core:\n  kind: mock\nauth:\n  enabled: true\n  file: " + users + "\n"
	if _, err := Load(writeConfig(t, noTLS)); err != nil {
		t.Fatalf("无 TLS 时不应要求 cookie_secure: %v", err)
	}
}

func TestAutoIntervalDefaultsAndCustom(t *testing.T) {
	cfg, err := Load(writeConfig(t, "core:\n  kind: mock\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sync.AutoInterval.Duration() != 0 {
		t.Fatalf("auto_interval 默认应为 0，得到 %v", cfg.Sync.AutoInterval)
	}
	path := writeConfig(t, "core:\n  kind: mock\nsync:\n  run_command: [\"/usr/local/bin/mirage\", \"sync\"]\n  auto_interval: 30m\n")
	cfg, err = Load(path)
	if err != nil {
		t.Fatalf("Load auto_interval: %v", err)
	}
	if cfg.Sync.AutoInterval.Duration() != 30*time.Minute {
		t.Fatalf("auto_interval = %v，期望 30m", cfg.Sync.AutoInterval)
	}
	// 显式 0 / 0s / 数字 0 都表示关闭，且不要求 run_command。
	for _, v := range []string{"0", "0s", "\"0\""} {
		cfg, err = Load(writeConfig(t, "core:\n  kind: mock\nsync:\n  auto_interval: "+v+"\n"))
		if err != nil {
			t.Fatalf("auto_interval=%s 应接受: %v", v, err)
		}
		if cfg.Sync.AutoInterval.Duration() != 0 {
			t.Fatalf("auto_interval=%s 应为 0，得到 %v", v, cfg.Sync.AutoInterval)
		}
	}
}

func TestAutoIntervalValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		want string
	}{
		{"without run_command", "core:\n  kind: mock\nsync:\n  auto_interval: 30m\n", "sync.auto_interval > 0 时必须配置 sync.run_command"},
		{"negative", "core:\n  kind: mock\nsync:\n  auto_interval: -1m\n", "不能为负数"},
		{"bad duration", "core:\n  kind: mock\nsync:\n  auto_interval: often\n", "非法时长"},
		{"number", "core:\n  kind: mock\nsync:\n  auto_interval: 30\n", "非法时长"},
		{"invalid run command with interval", "core:\n  kind: mock\nsync:\n  run_command: [\"mirage\", \"sync\"]\n  auto_interval: 30m\n", "绝对路径"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(writeConfig(t, tc.yaml)); err == nil || !contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v，期望包含 %q", err, tc.want)
			}
		})
	}
}
