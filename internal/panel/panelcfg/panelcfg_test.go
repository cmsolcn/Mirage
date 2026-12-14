package panelcfg

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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
		"xray 未实现":     "core:\n  kind: xray\n",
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
