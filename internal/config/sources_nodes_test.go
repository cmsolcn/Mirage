package config

import (
	"strings"
	"testing"
)

const (
	nodeUUID = "00000000-0000-0000-0000-000000000000"
	nodePBK  = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	nodeURI  = "vless://" + nodeUUID + "@node.example.com:443?encryption=none&security=reality&sni=www.example.com&fp=chrome&pbk=" + nodePBK + "&sid=0123456789abcdef&flow=xtls-rprx-vision&type=tcp#node-1"
)

func TestSourcesNodeURISource(t *testing.T) {
	content := "version: 1\nsource:\n  url: " + quoteYAML(nodeURI) + "\n"
	cfg, warns, err := loadSourcesContent(t, content)
	if err != nil {
		t.Fatalf("节点 URI 作为 source.url 应通过: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("warns = %v", warns)
	}
	if cfg.Source.URL != nodeURI {
		t.Errorf("URL 被改写: %q", cfg.Source.URL)
	}
	if cfg.Source.Nodes != nil {
		t.Errorf("nodes 应为空: %v", cfg.Source.Nodes)
	}
}

func TestSourcesNodesOnlyAndMerge(t *testing.T) {
	// 仅 source.nodes。
	content := "version: 1\nsource:\n  nodes:\n    - " + quoteYAML(nodeURI) + "\n"
	cfg, warns, err := loadSourcesContent(t, content)
	if err != nil {
		t.Fatalf("仅 source.nodes 应通过: %v", err)
	}
	if len(warns) != 0 || cfg.Source.URL != "" {
		t.Errorf("unexpected: warns=%v url=%q", warns, cfg.Source.URL)
	}
	if len(cfg.Source.Nodes) != 1 || cfg.Source.Nodes[0] != nodeURI {
		t.Errorf("nodes = %v", cfg.Source.Nodes)
	}

	// url + nodes 同时提供。
	withURL := "version: 1\nsource:\n  url: \"https://panel.example.com:2096/mihomo/SUB\"\n  nodes:\n    - " + quoteYAML(nodeURI) + "\n"
	cfg, warns, err = loadSourcesContent(t, withURL)
	if err != nil {
		t.Fatalf("url+nodes 应通过: %v", err)
	}
	if len(warns) != 0 || len(cfg.Source.Nodes) != 1 {
		t.Errorf("url+nodes: warns=%v nodes=%d", warns, len(cfg.Source.Nodes))
	}

	// panel_url/sub_id 合成的 URL + nodes。
	panel := "version: 1\nsource:\n  panel_url: \"https://panel.example.com:2096\"\n  sub_id: \"id-1\"\n  nodes:\n    - " + quoteYAML(nodeURI) + "\n"
	cfg, warns, err = loadSourcesContent(t, panel)
	if err != nil {
		t.Fatalf("panel+nodes 应通过: %v", err)
	}
	if len(warns) != 0 || cfg.Source.URL != "https://panel.example.com:2096/mihomo/id-1" || len(cfg.Source.Nodes) != 1 {
		t.Errorf("panel+nodes: warns=%v url=%q nodes=%d", warns, cfg.Source.URL, len(cfg.Source.Nodes))
	}
}

func TestSourcesNodeErrorsRedacted(t *testing.T) {
	secret := "TOPSECRET-9f2a"
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "source.url 节点缺字段",
			content: "version: 1\nsource:\n  url: \"vless://" + secret + "@example.com:443?security=tls#x\"\n",
			want:    "source.url",
		},
		{
			name:    "source.url 节点缺 uuid",
			content: "version: 1\nsource:\n  url: \"vless://example.com:443?security=tls#x\"\n",
			want:    "vless：缺少 uuid",
		},
		{
			name:    "source.url 未知节点协议",
			content: "version: 1\nsource:\n  url: \"wireguard://" + secret + "@example.com:51820?private-key=" + secret + "#x\"\n",
			want:    "wireguard",
		},
		{
			name:    "source.url 非法 http URL",
			content: "version: 1\nsource:\n  url: \"https://user:" + secret + "@\"\n",
			want:    "不是合法 URL",
		},
		{
			name:    "source.nodes 非法项",
			content: "version: 1\nsource:\n  nodes:\n    - \"vless://example.com:443?security=tls#x\"\n",
			want:    "source.nodes[0]",
		},
		{
			name:    "source.nodes 未知协议",
			content: "version: 1\nsource:\n  nodes:\n    - \"wireguard://" + secret + "@example.com:51820#x\"\n",
			want:    "source.nodes[0]",
		},
		{
			name:    "source.nodes 标量类型",
			content: "version: 1\nsource:\n  nodes: \"vless://" + secret + "@example.com:443#x\"\n",
			want:    "source.nodes 必须是节点 URI 字符串列表",
		},
		{
			name:    "source.nodes 非字符串项",
			content: "version: 1\nsource:\n  nodes:\n    - 123\n",
			want:    "source.nodes 第 1 项必须是字符串",
		},
		{
			name:    "source.nodes 空项",
			content: "version: 1\nsource:\n  nodes:\n    - \" \"\n",
			want:    "source.nodes[0] 不能为空",
		},
		{
			name:    "source.nodes 混合无效",
			content: "version: 1\nsource:\n  nodes:\n    - " + quoteYAML(nodeURI) + "\n    - \"not-a-uri\"\n",
			want:    "source.nodes[1]",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := loadSourcesContent(t, c.content)
			if err == nil {
				t.Fatalf("期望错误，但通过了")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误 = %q，期望包含 %q", err, c.want)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("错误泄漏了凭据: %v", err)
			}
			if strings.Contains(err.Error(), "/sub") || strings.Contains(err.Error(), nodePBK) {
				t.Errorf("错误泄漏了 URI 内容: %v", err)
			}
		})
	}
}

func TestSourcesNodesPanelPartialWarningAndLimit(t *testing.T) {
	// 仅有 panel_url（无 sub_id）+ nodes：警告并仅使用 nodes。
	content := "version: 1\nsource:\n  panel_url: \"https://panel.example.com:2096\"\n  nodes:\n    - " + quoteYAML(nodeURI) + "\n"
	cfg, warns, err := loadSourcesContent(t, content)
	if err != nil {
		t.Fatalf("panel 不完整 + nodes: %v", err)
	}
	if cfg.Source.URL != "" || len(cfg.Source.Nodes) != 1 {
		t.Errorf("unexpected: url=%q nodes=%d", cfg.Source.URL, len(cfg.Source.Nodes))
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "未同时提供") {
		t.Errorf("期望 panel 不完整警告，得到 %v", warns)
	}

	// 超过节点上限。
	lines := make([]string, 0, 5001)
	for i := 0; i < 5001; i++ {
		lines = append(lines, "    - "+quoteYAML(nodeURI))
	}
	over := "version: 1\nsource:\n  nodes:\n" + strings.Join(lines, "\n") + "\n"
	if _, _, err := loadSourcesContent(t, over); err == nil || !strings.Contains(err.Error(), "source.nodes 超过") {
		t.Errorf("超过上限应报错，得到 %v", err)
	}
}

func quoteYAML(s string) string {
	return "\"" + strings.ReplaceAll(s, "\"", "\\\"") + "\""
}
