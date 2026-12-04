package config

import (
	"strings"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/model"
)

// loadSourcesContent 把内容写到临时 sources.yaml 并加载。
func loadSourcesContent(t *testing.T, content string) (*model.Sources, []string, error) {
	t.Helper()
	path := writeInput(t, t.TempDir(), "sources.yaml", content)
	return LoadSources(path)
}

func TestSourcesDefaults(t *testing.T) {
	cfg, warns, err := loadSourcesContent(t, minimalSources)
	if err != nil {
		t.Fatalf("LoadSources: %v", err)
	}
	if len(warns) != 0 {
		t.Fatalf("不应有警告，得到 %v", warns)
	}

	checks := []struct {
		name string
		got  any
		want any
	}{
		{"Version", cfg.Version, 1},
		{"Source.Type", cfg.Source.Type, "subscription"},
		{"Source.Timeout", cfg.Source.Timeout.Duration(), 20 * time.Second},
		{"Source.Retries", cfg.Source.Retries, 2},
		{"Source.UserAgentPrefix", strings.HasPrefix(cfg.Source.UserAgent, "mirage/"), true},
		{"Mihomo.Binary", cfg.Mihomo.Binary, "mihomo"},
		{"Mihomo.ConfigPath", cfg.Mihomo.ConfigPath, "/etc/mihomo/config.yaml"},
		{"Mihomo.Group", cfg.Mihomo.Group, "mihomo"},
		{"Validate.Timeout", cfg.Validate.Timeout.Duration(), 10 * time.Second},
		{"Reload.Mode", cfg.Reload.Mode, "controller"},
		{"Reload.Timeout", cfg.Reload.Timeout.Duration(), 10 * time.Second},
		{"Probe.Controller", cfg.Reload.Probe.Controller, true},
		{"Connectivity.Enabled", cfg.Reload.Probe.Connectivity.Enabled, false},
		{"Connectivity.URL", cfg.Reload.Probe.Connectivity.URL, "http://www.gstatic.com/generate_204"},
		{"Connectivity.Timeout", cfg.Reload.Probe.Connectivity.Timeout.Duration(), 8 * time.Second},
		{"State.Dir", cfg.State.Dir, "/var/lib/mirage"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v，期望 %v", c.name, c.got, c.want)
		}
	}
}

func TestSourcesComposeFromPanel(t *testing.T) {
	content := `version: 1
source:
  panel_url: "https://panel.example.com:2096/"
  sub_id: "sub id/1"
`
	cfg, warns, err := loadSourcesContent(t, content)
	if err != nil {
		t.Fatalf("LoadSources: %v", err)
	}
	if len(warns) != 0 {
		t.Fatalf("不应有警告，得到 %v", warns)
	}
	const want = "https://panel.example.com:2096/mihomo/sub%20id%2F1"
	if cfg.Source.URL != want {
		t.Errorf("合成订阅地址 = %q，期望 %q", cfg.Source.URL, want)
	}
}

func TestSourcesURLTakesPrecedence(t *testing.T) {
	content := `version: 1
source:
  url: "https://direct.example.com/sub"
  panel_url: "https://panel.example.com:2096"
  sub_id: "SUBID"
`
	cfg, warns, err := loadSourcesContent(t, content)
	if err != nil {
		t.Fatalf("LoadSources: %v", err)
	}
	if cfg.Source.URL != "https://direct.example.com/sub" {
		t.Errorf("URL 应优先，得到 %q", cfg.Source.URL)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "以 source.url 为准") {
		t.Errorf("应有 URL 优先级警告，得到 %v", warns)
	}
}

func TestSourcesHTTPLoopbackAllowed(t *testing.T) {
	content := `version: 1
source:
  url: "http://127.0.0.1:2096/mihomo/SUBID"
`
	if _, _, err := loadSourcesContent(t, content); err != nil {
		t.Fatalf("http 回环地址应允许: %v", err)
	}
}

func TestSourcesInsecureHTTPAllowedExplicitly(t *testing.T) {
	content := `version: 1
source:
  url: "http://panel.example.com:2096/mihomo/SUBID"
  allow_insecure_http: true
`
	if _, _, err := loadSourcesContent(t, content); err != nil {
		t.Fatalf("显式允许的明文 http 应通过: %v", err)
	}
}

func TestSourcesErrors(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "version 缺失",
			content: "source:\n  url: \"https://panel.example.com/mihomo/x\"\n",
			want:    "version 必须为 1",
		},
		{
			name:    "version 错误",
			content: "version: 2\nsource:\n  url: \"https://panel.example.com/mihomo/x\"\n",
			want:    "version 必须为 1",
		},
		{
			name:    "缺少订阅地址",
			content: "version: 1\n",
			want:    "必须提供 source.url",
		},
		{
			name:    "未知字段",
			content: minimalSources + "extra: 1\n",
			want:    "field",
		},
		{
			name:    "明文 http 非回环",
			content: "version: 1\nsource:\n  url: \"http://panel.example.com:2096/mihomo/x\"\n",
			want:    "allow_insecure_http",
		},
		{
			name:    "URL 含 userinfo",
			content: "version: 1\nsource:\n  url: \"https://user:pass@panel.example.com/x\"\n",
			want:    "不允许包含用户信息",
		},
		{
			name:    "非 http(s) scheme",
			content: "version: 1\nsource:\n  url: \"ftp://panel.example.com/x\"\n",
			want:    "只支持 https",
		},
		{
			name:    "panel_url 缺少 sub_id",
			content: "version: 1\nsource:\n  panel_url: \"https://panel.example.com:2096\"\n",
			want:    "必须提供 source.url",
		},
		{
			name:    "相对 config_path",
			content: minimalSources + "mihomo:\n  config_path: config.yaml\n",
			want:    "必须是绝对路径",
		},
		{
			name:    "相对二进制路径",
			content: minimalSources + "mihomo:\n  binary: bin/mihomo\n",
			want:    "不是绝对路径",
		},
		{
			name: "非法时长",
			content: `version: 1
source:
  url: "https://panel.example.com/mihomo/x"
  timeout: abc
`,
			want: "非法时长",
		},
		{
			name: "retries 为负",
			content: `version: 1
source:
  url: "https://panel.example.com/mihomo/x"
  retries: -1
`,
			want: "不能为负数",
		},
		{
			name:    "reload.mode 非法",
			content: minimalSources + "reload:\n  mode: restart\n",
			want:    "reload.mode 只支持",
		},
		{
			name:    "connectivity URL 非法",
			content: minimalSources + "reload:\n  probe:\n    connectivity:\n      enabled: true\n      url: \"nope\"\n",
			want:    "不是合法 URL",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := loadSourcesContent(t, c.content)
			if err == nil {
				t.Fatalf("期望报错，但通过了")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误信息 = %q，期望包含 %q", err, c.want)
			}
		})
	}
}
