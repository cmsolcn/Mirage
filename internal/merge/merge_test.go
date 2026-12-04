package merge_test

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/config"
	"github.com/cmsolcn/mirage/internal/merge"
	"github.com/cmsolcn/mirage/internal/model"
)

// updateGolden 生成/刷新 golden 文件；更新后必须人工 review diff。
var updateGolden = flag.Bool("update", false, "更新 golden 文件")

// readTestdata 读取 testdata 下的文件。
func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("读取 testdata/%s: %v", name, err)
	}
	return data
}

// loadOverlay 用生产加载器解析覆盖层 fixture，确保测试走与线上一致的路径。
func loadOverlay(t *testing.T, name string) *model.Overlay {
	t.Helper()
	ov, warns, err := config.LoadOverlay(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("LoadOverlay(%s): %v", name, err)
	}
	if len(warns) != 0 {
		t.Fatalf("LoadOverlay(%s) 意外警告: %v", name, warns)
	}
	return ov
}

// mustMerge 执行 Parse + Merge，失败即终止。
func mustMerge(t *testing.T, baseName, overlayName string) (merge.Document, []string, []byte) {
	t.Helper()
	base, err := merge.Parse(readTestdata(t, baseName))
	if err != nil {
		t.Fatalf("Parse(%s): %v", baseName, err)
	}
	var overlay *model.Overlay
	if overlayName != "" {
		overlay = loadOverlay(t, overlayName)
	}
	final, warns, err := merge.Merge(base, overlay)
	if err != nil {
		t.Fatalf("Merge(%s, %s): %v", baseName, overlayName, err)
	}
	out, err := merge.Render(final)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return final, warns, out
}

// TestMergeGolden 用 golden 文件锁定合并/占位/渲染的完整输出。
func TestMergeGolden(t *testing.T) {
	cases := []struct {
		name    string
		base    string
		overlay string
		want    string
	}{
		{"minimal", "base_minimal.yaml", "", "minimal.golden.yaml"},
		{"full", "base_merge.yaml", "overlay_full.yaml", "full.golden.yaml"},
		{"defaults", "base_defaults.yaml", "", "defaults.golden.yaml"},
		{"placeholders", "base_minimal.yaml", "overlay_placeholders.yaml", "placeholders.golden.yaml"},
		{"anchor", "base_anchor.yaml", "", "anchor.golden.yaml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, got := mustMerge(t, tc.base, tc.overlay)
			goldenPath := filepath.Join("testdata", tc.want)
			if *updateGolden {
				if err := os.WriteFile(goldenPath, got, 0o644); err != nil {
					t.Fatalf("写入 golden: %v", err)
				}
				return
			}
			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("读取 golden（可运行 go test -run TestMergeGolden -update 生成）: %v", err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("渲染结果与 golden 不一致\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// TestMergeDeterministic 验证同一输入两次合并渲染字节一致（D11）。
func TestMergeDeterministic(t *testing.T) {
	_, _, first := mustMerge(t, "base_merge.yaml", "overlay_full.yaml")
	_, _, second := mustMerge(t, "base_merge.yaml", "overlay_full.yaml")
	if !bytes.Equal(first, second) {
		t.Fatalf("两次渲染结果不一致（违反 D11）")
	}

	base, err := merge.Parse(readTestdata(t, "base_minimal.yaml"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out1, err := merge.Render(base)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	out2, err := merge.Render(base)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatalf("同一 Document 两次 Render 不一致")
	}
}

// TestRenderNoAnchors 验证锚点/别名在解析归一化后不会出现在输出中（§6.8）。
func TestRenderNoAnchors(t *testing.T) {
	final, _, out := mustMerge(t, "base_anchor.yaml", "")
	rendered := string(out)
	if strings.Contains(rendered, "&") || strings.Contains(rendered, "*common") || strings.Contains(rendered, "<<:") {
		t.Errorf("渲染结果不应包含锚点/别名标志:\n%s", rendered)
	}
	proxies, ok := final["proxies"].([]any)
	if !ok || len(proxies) != 2 {
		t.Fatalf("proxies 解析异常: %#v", final["proxies"])
	}
	for i, item := range proxies {
		proxy := item.(map[string]any)
		if proxy["udp"] != true || proxy["tls"] != true {
			t.Errorf("proxies[%d] 未展开锚点合并字段: %#v", i, proxy)
		}
	}
}

// TestMergeDefaultGroups 验证 D9 默认分组与默认规则，并产生提示。
func TestMergeDefaultGroups(t *testing.T) {
	final, warns, _ := mustMerge(t, "base_defaults.yaml", "")
	if len(warns) != 2 {
		t.Errorf("warnings = %v，期望 2 条（默认分组 + 默认规则）", warns)
	}
	groups, ok := final["proxy-groups"].([]any)
	if !ok || len(groups) != 2 {
		t.Fatalf("proxy-groups = %#v，期望 2 组", final["proxy-groups"])
	}
	proxy := groups[0].(map[string]any)
	if proxy["name"] != "PROXY" || proxy["type"] != "select" {
		t.Errorf("第一组应为 PROXY/select，得到 %#v", proxy)
	}
	names := proxy["proxies"].([]any)
	if len(names) != 4 || names[0] != "自动" || names[1] != "DIRECT" {
		t.Errorf("PROXY 分组 proxies = %v，期望 [自动 DIRECT 节点1 节点2]", names)
	}
	rules := final["rules"].([]string)
	if len(rules) != 1 || rules[0] != "MATCH,PROXY" {
		t.Errorf("rules = %v，期望 [MATCH,PROXY]", rules)
	}
}

// TestMergePlaceholders 验证 []、*、$ALL 展开为节点名单（§6.7）。
func TestMergePlaceholders(t *testing.T) {
	final, _, _ := mustMerge(t, "base_minimal.yaml", "overlay_placeholders.yaml")
	groups := final["proxy-groups"].([]any)
	byName := map[string][]any{}
	for _, item := range groups {
		g := item.(map[string]any)
		byName[g["name"].(string)] = g["proxies"].([]any)
	}
	if got := byName["PROXY"]; len(got) != 2 || got[0] != "DIRECT" || got[1] != "node-a|📊2.00TB" {
		t.Errorf("PROXY = %v，期望 [DIRECT node-a]", got)
	}
	if got := byName["自动"]; len(got) != 1 || got[0] != "node-a|📊2.00TB" {
		t.Errorf("自动 = %v，期望 [node-a]", got)
	}
	if got := byName["全部"]; len(got) != 1 || got[0] != "node-a|📊2.00TB" {
		t.Errorf("全部 = %v，期望 [node-a]", got)
	}
}

// TestMergeErrors 覆盖各类输入错误与退出码依据（ErrUpstream / ErrSemantic）。
func TestMergeErrors(t *testing.T) {
	baseWith := func(proxies, rules string) []byte {
		return []byte("proxies:\n" + proxies + "proxy-groups:\n  - name: PROXY\n    type: select\n    proxies: [DIRECT]\nrules:\n" + rules)
	}

	tests := []struct {
		name string
		base []byte
		want error
	}{
		{
			name: "非法 YAML",
			base: []byte("proxies: [\n"),
			want: merge.ErrUpstream,
		},
		{
			name: "空内容",
			base: []byte("\n"),
			want: merge.ErrUpstream,
		},
		{
			name: "proxies 为空",
			base: []byte("proxies: []\nproxy-groups: []\nrules: []\n"),
			want: merge.ErrUpstream,
		},
		{
			name: "节点重名",
			base: baseWith(
				"  - {name: same, type: socks5, server: 127.0.0.1, port: 1080}\n"+
					"  - {name: same, type: socks5, server: 127.0.0.1, port: 1081}\n",
				"  - MATCH,PROXY\n",
			),
			want: merge.ErrSemantic,
		},
		{
			name: "悬空规则引用",
			base: baseWith(
				"  - {name: n1, type: socks5, server: 127.0.0.1, port: 1080}\n",
				"  - MATCH,MISSING\n",
			),
			want: merge.ErrSemantic,
		},
		{
			name: "分组名重复",
			base: []byte("proxies:\n  - {name: n1, type: socks5, server: 127.0.0.1, port: 1080}\n" +
				"proxy-groups:\n  - {name: A, type: select, proxies: [n1]}\n  - {name: A, type: select, proxies: [n1]}\nrules:\n  - MATCH,A\n"),
			want: merge.ErrSemantic,
		},
		{
			name: "规则格式非法",
			base: baseWith(
				"  - {name: n1, type: socks5, server: 127.0.0.1, port: 1080}\n",
				"  - just-a-token\n",
			),
			want: merge.ErrSemantic,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := merge.Parse(tc.base)
			if err != nil {
				if !errors.Is(err, tc.want) {
					t.Fatalf("Parse 错误 = %v，期望 %v", err, tc.want)
				}
				return
			}
			base, _ := merge.Parse(tc.base)
			if _, _, err := merge.Merge(base, nil); !errors.Is(err, tc.want) {
				t.Fatalf("Merge 错误 = %v，期望 %v", err, tc.want)
			}
		})
	}
}

// TestMergeLogicalRule 验证含括号逗号的逻辑规则仍能提取策略并通过悬空检查。
func TestMergeLogicalRule(t *testing.T) {
	data := []byte(`proxies:
  - {name: n1, type: socks5, server: 127.0.0.1, port: 1080}
proxy-groups:
  - {name: PROXY, type: select, proxies: [n1, DIRECT]}
rules:
  - AND,((DOMAIN,api.example.com),(NETWORK,tcp)),PROXY
  - MATCH,PROXY
`)
	base, err := merge.Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, _, err := merge.Merge(base, nil); err != nil {
		t.Fatalf("逻辑规则应通过检查，得到: %v", err)
	}
}
