package config

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/model"
)

// loadOverlayContent 把内容写到临时 overlay.yaml 并加载。
func loadOverlayContent(t *testing.T, content string) (*model.Overlay, []string, error) {
	t.Helper()
	path := writeInput(t, t.TempDir(), "overlay.yaml", content)
	return LoadOverlay(path)
}

func TestLoadOverlayDirectives(t *testing.T) {
	content := `mixed-port: 7890
mode: rule
prepend-rules:
  - "DOMAIN,example.com,DIRECT"
append-rules:
  - "MATCH,PROXY"
prepend-proxies:
  - {name: "LOCAL", type: direct}
append-proxy-groups:
  - {name: "EXTRA", type: select, proxies: [LOCAL]}
`
	ov, warns, err := loadOverlayContent(t, content)
	if err != nil {
		t.Fatalf("LoadOverlay: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("不应有警告，得到 %v", warns)
	}
	if len(ov.PrependRules) != 1 || ov.PrependRules[0] != "DOMAIN,example.com,DIRECT" {
		t.Errorf("PrependRules = %v", ov.PrependRules)
	}
	if len(ov.AppendRules) != 1 || ov.AppendRules[0] != "MATCH,PROXY" {
		t.Errorf("AppendRules = %v", ov.AppendRules)
	}
	if len(ov.PrependProxies) != 1 {
		t.Errorf("PrependProxies = %v", ov.PrependProxies)
	}
	if len(ov.AppendProxyGroups) != 1 {
		t.Errorf("AppendProxyGroups = %v", ov.AppendProxyGroups)
	}
	for _, key := range []string{"prepend-rules", "append-rules", "prepend-proxies", "append-proxy-groups"} {
		if _, ok := ov.Raw[key]; ok {
			t.Errorf("指令键 %q 不应保留在 Raw 中", key)
		}
	}
	if got := fmt.Sprint(ov.Raw["mixed-port"]); got != "7890" {
		t.Errorf("Raw[mixed-port] = %q", got)
	}
}

func TestLoadOverlayMissing(t *testing.T) {
	ov, warns, err := LoadOverlay(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil || ov != nil || warns != nil {
		t.Fatalf("缺失文件应返回 (nil, nil, nil)，得到 (%v, %v, %v)", ov, warns, err)
	}
}

func TestLoadOverlayEmptyFile(t *testing.T) {
	ov, warns, err := loadOverlayContent(t, "  \n")
	if err != nil {
		t.Fatalf("空 overlay 文件应被视为空覆盖: %v", err)
	}
	if ov == nil || ov.Raw == nil {
		t.Fatalf("应返回空 Overlay")
	}
	if len(warns) != 0 {
		t.Errorf("不应有警告，得到 %v", warns)
	}
}

func TestLoadOverlayErrors(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{name: "禁止 proxies", content: "proxies: []\n", want: "不允许出现"},
		{name: "禁止 proxy-providers", content: "proxy-providers: {}\n", want: "完整本地配置模式"},
		{name: "未知指令键", content: "prepend-foo: []\n", want: "未知指令键"},
		{name: "规则类型错误", content: "prepend-rules: x\n", want: "必须是字符串数组"},
		{name: "代理类型错误", content: "append-proxies: [1]\n", want: "必须是映射"},
		{name: "root 不是映射", content: "- a\n", want: "cannot unmarshal"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := loadOverlayContent(t, c.content)
			if err == nil {
				t.Fatalf("期望报错，但通过了")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误信息 = %q，期望包含 %q", err, c.want)
			}
		})
	}
}
