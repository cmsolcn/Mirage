package patch

import (
	"errors"
	"testing"

	"github.com/cmsolcn/mirage/internal/model"
)

// proxyNode 构造测试用节点。
func proxyNode(fields map[string]any) map[string]any { return fields }

// mustApply 执行 Apply 并要求成功。
func mustApply(t *testing.T, proxies []any, patches *model.Patches) []any {
	t.Helper()
	out, err := Apply(proxies, patches)
	if err != nil {
		t.Fatalf("Apply 失败: %v", err)
	}
	return out
}

func boolPtr(v bool) *bool { return &v }

func TestApplyMatch(t *testing.T) {
	proxies := []any{
		proxyNode(map[string]any{"name": "node-1", "type": "vless", "tls": true, "port": 443}),
		proxyNode(map[string]any{"name": "node-2", "type": "vmess", "tls": false, "port": 8443}),
		proxyNode(map[string]any{"name": "out-3", "type": "vless"}),
	}
	patches := &model.Patches{Patches: []model.PatchRule{{
		Name:  "vision",
		Match: map[string]any{"type": "vless", "tls": true},
		Set:   map[string]any{"flow": "xtls-rprx-vision"},
	}}}

	out := mustApply(t, proxies, patches)
	node := out[0].(map[string]any)
	if node["flow"] != "xtls-rprx-vision" {
		t.Errorf("node-1 flow = %#v，期望补齐", node["flow"])
	}
	if _, ok := out[1].(map[string]any)["flow"]; ok {
		t.Errorf("node-2 不应被匹配")
	}
	if _, ok := out[2].(map[string]any)["flow"]; ok {
		t.Errorf("out-3 缺少 tls 字段，不应被匹配（缺失字段视为不匹配）")
	}
}

func TestApplyANDAndRegex(t *testing.T) {
	proxies := []any{
		proxyNode(map[string]any{"name": "hk-01|📊2.00TB", "type": "vless"}),
		proxyNode(map[string]any{"name": "us-01|📊2.00TB", "type": "vless"}),
		proxyNode(map[string]any{"name": "hk-02|📊2.00TB", "type": "vmess"}),
	}
	patches := &model.Patches{Patches: []model.PatchRule{{
		Match: map[string]any{"name": "^hk-", "type": "vless"},
		Set:   map[string]any{"udp": true},
	}}}

	out := mustApply(t, proxies, patches)
	if out[0].(map[string]any)["udp"] != true {
		t.Errorf("hk-01 应匹配")
	}
	if _, ok := out[1].(map[string]any)["udp"]; ok {
		t.Errorf("us-01 不匹配")
	}
	if _, ok := out[2].(map[string]any)["udp"]; ok {
		t.Errorf("hk-02 类型不匹配")
	}
}

func TestApplyExactValues(t *testing.T) {
	proxies := []any{
		proxyNode(map[string]any{"port": 443, "tls": true}),
		proxyNode(map[string]any{"port": 8443, "tls": false}),
		proxyNode(map[string]any{"port": 443}),
	}
	patches := &model.Patches{Patches: []model.PatchRule{{
		Match: map[string]any{"port": 443, "tls": true},
		Set:   map[string]any{"seen": true},
	}}}

	out := mustApply(t, proxies, patches)
	if out[0].(map[string]any)["seen"] != true {
		t.Errorf("第一个节点应匹配")
	}
	if _, ok := out[1].(map[string]any)["seen"]; ok {
		t.Errorf("第二个节点 tls=false 不应匹配")
	}
	if _, ok := out[2].(map[string]any)["seen"]; ok {
		t.Errorf("第三个节点缺失 tls 不应匹配")
	}
}

func TestApplyEmptyMatchMatchesAll(t *testing.T) {
	proxies := []any{
		proxyNode(map[string]any{"name": "a"}),
		proxyNode(map[string]any{"name": "b"}),
	}
	patches := &model.Patches{Patches: []model.PatchRule{{
		Set: map[string]any{"udp": true},
	}}}

	out := mustApply(t, proxies, patches)
	for i, item := range out {
		if item.(map[string]any)["udp"] != true {
			t.Errorf("节点 %d 未被空 match 规则命中", i)
		}
	}
}

func TestApplySetNestedCreatesAndOverwrites(t *testing.T) {
	proxies := []any{proxyNode(map[string]any{"name": "a"})}
	patches := &model.Patches{Patches: []model.PatchRule{{
		Set: map[string]any{
			"reality-opts.support-x25519mlkem768": true,
			"reality-opts.public-key":             "AAAA",
			"udp":                                 true,
		},
	}}}

	out := mustApply(t, proxies, patches)
	node := out[0].(map[string]any)
	reality, ok := node["reality-opts"].(map[string]any)
	if !ok {
		t.Fatalf("reality-opts 未创建: %#v", node["reality-opts"])
	}
	if reality["support-x25519mlkem768"] != true || reality["public-key"] != "AAAA" {
		t.Errorf("reality-opts = %#v", reality)
	}
	if node["udp"] != true {
		t.Errorf("udp 未写入")
	}
}

func TestApplyDelete(t *testing.T) {
	proxies := []any{proxyNode(map[string]any{
		"name": "a",
		"reality-opts": map[string]any{
			"short-id":               "0123abcd",
			"public-key":             "AAAA",
			"support-x25519mlkem768": true,
		},
		"legacy": "x",
	})}
	patches := &model.Patches{Patches: []model.PatchRule{{
		Match:  map[string]any{"name": "a"},
		Delete: []string{"reality-opts.short-id", "legacy", "not.exist.path"},
	}}}

	out := mustApply(t, proxies, patches)
	node := out[0].(map[string]any)
	reality := node["reality-opts"].(map[string]any)
	if _, ok := reality["short-id"]; ok {
		t.Errorf("short-id 应被删除")
	}
	if reality["public-key"] != "AAAA" {
		t.Errorf("其他字段不应受影响")
	}
	if _, ok := node["legacy"]; ok {
		t.Errorf("legacy 应被删除")
	}
	if _, ok := node["not"]; ok {
		t.Errorf("不存在的路径不应创建中间层")
	}
}

func TestApplyOrderLaterWins(t *testing.T) {
	proxies := []any{proxyNode(map[string]any{"name": "a"})}
	patches := &model.Patches{Patches: []model.PatchRule{
		{Set: map[string]any{"udp": true}},
		{Set: map[string]any{"udp": false}},
	}}

	out := mustApply(t, proxies, patches)
	if out[0].(map[string]any)["udp"] != false {
		t.Errorf("后应用的规则应覆盖前者")
	}
}

func TestApplyDisabledRuleSkipped(t *testing.T) {
	proxies := []any{proxyNode(map[string]any{"name": "a"})}
	patches := &model.Patches{Patches: []model.PatchRule{
		{Enabled: boolPtr(false), Set: map[string]any{"udp": true}},
	}}

	out := mustApply(t, proxies, patches)
	if _, ok := out[0].(map[string]any)["udp"]; ok {
		t.Errorf("禁用的规则不应生效")
	}
}

func TestApplyNilPatches(t *testing.T) {
	proxies := []any{proxyNode(map[string]any{"name": "a"})}
	out, err := Apply(proxies, nil)
	if err != nil {
		t.Fatalf("Apply(nil) 失败: %v", err)
	}
	if len(out) != 1 {
		t.Errorf("proxies 不应变化")
	}
}

func TestApplyConflict(t *testing.T) {
	proxies := []any{proxyNode(map[string]any{"name": "a", "type": "vless"})}
	patches := &model.Patches{Patches: []model.PatchRule{{
		Set: map[string]any{"type.nested": true}, // type 是字符串，不能作为中间层
	}}}

	_, err := Apply(proxies, patches)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("期望 ErrConflict，得到 %v", err)
	}
}

func TestApplyInvalidProxyItem(t *testing.T) {
	_, err := Apply([]any{"not-a-map"}, &model.Patches{Patches: []model.PatchRule{{Set: map[string]any{"udp": true}}}})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("期望 ErrConflict，得到 %v", err)
	}
}

func TestApplyInvalidRegexDefensive(t *testing.T) {
	// 加载期会拦截非法正则；此处验证直接构造模型时的防御性错误。
	proxies := []any{proxyNode(map[string]any{"name": "a"})}
	patches := &model.Patches{Patches: []model.PatchRule{{
		Match: map[string]any{"name": "["},
		Set:   map[string]any{"udp": true},
	}}}

	_, err := Apply(proxies, patches)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("期望 ErrConflict，得到 %v", err)
	}
}
