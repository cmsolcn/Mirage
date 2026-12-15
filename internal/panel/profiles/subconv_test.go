package profiles

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	profUUID   = "00000000-0000-0000-0000-000000000000"
	profPBK    = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	profSecret = "PROF-SECRET-9f2a"
)

func profSS(name string) string {
	return "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:"+profSecret+"@ss.example.com:8388")) + "#" + name
}

func profVless(name string) string {
	return "vless://" + profUUID + "@vless.example.com:443?encryption=none&flow=xtls-rprx-vision&fp=chrome&pbk=" + profPBK +
		"&security=reality&sid=0123456789abcdef&sni=www.example.com&type=tcp#" + name
}

func profTrojan(name string) string {
	return "trojan://" + profSecret + "@trojan.example.com:443?sni=trojan.example.com&type=tcp#" + name
}

func decodeProfilesYAML(t *testing.T, content []byte) ([]any, map[string]any) {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal(content, &doc); err != nil {
		t.Fatalf("内容不是合法 YAML: %v", err)
	}
	proxies, _ := doc["proxies"].([]any)
	return proxies, doc
}

func proxyNames(proxies []any) []string {
	out := make([]string, 0, len(proxies))
	for _, item := range proxies {
		node, _ := item.(map[string]any)
		name, _ := node["name"].(string)
		out = append(out, name)
	}
	return out
}

// TestCreateClashContentPreserved 验证 Clash 输入内容按原字节保存（既有行为不变）。
func TestCreateClashContentPreserved(t *testing.T) {
	store := newFileStore(t)
	detail, err := store.Create(Input{Name: "clash", Type: TypeManual, Content: []byte(testContent)})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if detail.NodeCount != 2 {
		t.Fatalf("NodeCount = %d", detail.NodeCount)
	}
	got, err := store.Subscription(detail.ID)
	if err != nil || string(got) != testContent {
		t.Errorf("Clash 内容应逐字节保留: err=%v", err)
	}
}

func TestCreateAndReplaceURIContent(t *testing.T) {
	store := newFileStore(t)
	plain := strings.Join([]string{profSS("dup"), profVless("dup"), profTrojan("tr")}, "\n") + "\n"
	detail, err := store.Create(Input{Name: "uris", Type: TypeManual, Content: []byte(plain)})
	if err != nil {
		t.Fatalf("Create URI 列表: %v", err)
	}
	if detail.NodeCount != 3 {
		t.Fatalf("NodeCount = %d，期望 3", detail.NodeCount)
	}
	if len(detail.Nodes) != 3 || detail.Nodes[0].Name != "dup" || detail.Nodes[1].Name != "dup 2" || detail.Nodes[2].Name != "tr" {
		t.Errorf("节点摘要异常: %+v", detail.Nodes)
	}
	content, err := store.Subscription(detail.ID)
	if err != nil {
		t.Fatalf("Subscription: %v", err)
	}
	proxies, doc := decodeProfilesYAML(t, content)
	if len(proxies) != 3 {
		t.Fatalf("存储内容 proxies = %d", len(proxies))
	}
	if _, ok := doc["proxy-groups"]; !ok {
		t.Errorf("URI 规范化结果应包含 proxy-groups")
	}
	if _, ok := doc["rules"]; !ok {
		t.Errorf("URI 规范化结果应包含 rules")
	}
	if !strings.Contains(string(content), "reality-opts") || !strings.Contains(string(content), "public-key") {
		t.Errorf("vless reality 字段未生成")
	}
	// 内置订阅 token 返回同样的 Clash YAML。
	token := strings.TrimPrefix(detail.SubPath, "/sub/")
	byToken, err := store.ByToken(token)
	if err != nil || string(byToken) != string(content) {
		t.Errorf("ByToken 内容不一致: %v", err)
	}

	// base64 刷新 → 存为 Clash YAML。
	b64 := base64.StdEncoding.EncodeToString([]byte(profVless("fresh") + "\n" + profTrojan("fresh2") + "\n"))
	updated, err := store.ReplaceContent(detail.ID, []byte(b64), "upload=1; download=2; total=3; expire=0", 6)
	if err != nil {
		t.Fatalf("ReplaceContent base64: %v", err)
	}
	if updated.NodeCount != 2 || updated.IntervalHours != 6 {
		t.Errorf("updated = %+v", updated.Summary)
	}
	if updated.Usage == nil || updated.Usage.Total != 3 {
		t.Errorf("userinfo 未保存: %+v", updated.Usage)
	}
	content, _ = store.Subscription(detail.ID)
	proxies, _ = decodeProfilesYAML(t, content)
	if names := proxyNames(proxies); len(names) != 2 || names[0] != "fresh" || names[1] != "fresh2" {
		t.Errorf("刷新后节点 = %v", names)
	}

	// 非法刷新不改变旧快照。
	before := string(content)
	if _, err := store.ReplaceContent(detail.ID, []byte("<html>bad</html>"), "", 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("HTML 刷新应返回 ErrInvalid，得到 %v", err)
	}
	if after, _ := store.Subscription(detail.ID); string(after) != before {
		t.Error("非法刷新不应改动旧快照")
	}
}

func TestAddNodesURIForms(t *testing.T) {
	store := newFileStore(t)
	detail, err := store.Create(Input{Name: "nodes", Type: TypeManual, Content: []byte(testContent)})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// 明文 URI 行，含节点内重名（dup/dup 2）。
	uris := strings.Join([]string{profSS("c"), profVless("dup"), profTrojan("dup")}, "\n")
	res, err := store.AddNodes(detail.ID, []byte(uris), false)
	if err != nil {
		t.Fatalf("AddNodes URI: %v", err)
	}
	if res.Added != 3 || res.NodeCount != 5 {
		t.Fatalf("AddNodes result = %+v", res)
	}

	// 与现有节点重名 → ErrConflict；replace=true 覆盖。
	if _, err := store.AddNodes(detail.ID, []byte(profVless("a")), false); !errors.Is(err, ErrConflict) {
		t.Errorf("重名应返回 ErrConflict，得到 %v", err)
	}
	rep, err := store.AddNodes(detail.ID, []byte(profVless("a")), true)
	if err != nil || rep.Replaced != 1 || rep.NodeCount != 5 {
		t.Errorf("replace AddNodes = %+v, err=%v", rep, err)
	}

	// base64 节点列表。
	b64 := base64.StdEncoding.EncodeToString([]byte(profSS("b64-node") + "\n"))
	res, err = store.AddNodes(detail.ID, []byte(b64), false)
	if err != nil || res.Added != 1 || res.NodeCount != 6 {
		t.Errorf("base64 AddNodes = %+v, err=%v", res, err)
	}

	// YAML 字符串数组形式的 URI 列表。
	yamlList := "- \"" + profTrojan("yaml-uri-1") + "\"\n- \"" + profSS("yaml-uri-2") + "\"\n"
	res, err = store.AddNodes(detail.ID, []byte(yamlList), false)
	if err != nil || res.Added != 2 || res.NodeCount != 8 {
		t.Errorf("YAML URI 列表 AddNodes = %+v, err=%v", res, err)
	}

	// 非法 URI → ErrInvalid，且不回显凭据。
	bad := "vless://" + profSecret + "@example.com:443?security=tls#x"
	if _, err := store.AddNodes(detail.ID, []byte(bad), false); !errors.Is(err, ErrInvalid) {
		t.Errorf("非法 URI 应返回 ErrInvalid，得到 %v", err)
	} else if strings.Contains(err.Error(), profSecret) {
		t.Errorf("错误泄漏凭据: %v", err)
	}
}

func TestBackupImportURIContent(t *testing.T) {
	store := newFileStore(t)
	plain := profSS("bk-ss") + "\n" + profVless("bk-vless") + "\n"
	bundle := &Bundle{
		Schema: BundleSchema, Kind: BundleKind,
		Profiles: []BundleProfile{{
			Name: "备份 URI 订阅", Type: TypeManual, SubToken: "00112233445566778899aabbccddeeff",
			Content: plain, IntervalHours: 6,
		}},
	}
	res, err := ImportBundle(store, bundle, ModeMerge)
	if err != nil || res.Imported != 1 {
		t.Fatalf("ImportBundle: res=%+v err=%v", res, err)
	}
	list, _ := store.List()
	if len(list) != 1 || list[0].NodeCount != 2 {
		t.Fatalf("导入后列表: %+v", list)
	}
	content, err := store.Subscription(list[0].ID)
	if err != nil {
		t.Fatalf("Subscription: %v", err)
	}
	proxies, _ := decodeProfilesYAML(t, content)
	if len(proxies) != 2 {
		t.Fatalf("备份导入的 URI 内容未规范化为 Clash: %d", len(proxies))
	}
	if _, ok := store.ByToken("00112233445566778899aabbccddeeff"); ok != nil {
		t.Errorf("内置 token 未保留: %v", ok)
	}
	// 导出备份中的 content 已是 Clash YAML。
	exported, err := ExportBundle(store)
	if err != nil || len(exported.Profiles) != 1 {
		t.Fatalf("ExportBundle: %v", err)
	}
	if !strings.Contains(exported.Profiles[0].Content, "proxies:") {
		t.Errorf("导出备份 content 应为 Clash YAML: %q", exported.Profiles[0].Content)
	}
	// 全局节点导出仅含节点。
	nodesYAML, err := store.ExportAllNodes("yaml")
	if err != nil || !strings.Contains(string(nodesYAML), "mirage-profiles-nodes") {
		t.Errorf("ExportAllNodes: %v", err)
	}

	// 非法内容（含凭据）导致整包失败且零变更；错误不回显凭据。
	bad := &Bundle{
		Schema: BundleSchema, Kind: BundleKind,
		Profiles: []BundleProfile{{Name: "bad", Content: "vless://" + profSecret + "@example.com:443?security=tls#x"}},
	}
	if _, err := ImportBundle(store, bad, ModeReplace); !errors.Is(err, ErrInvalid) {
		t.Errorf("非法备份应返回 ErrInvalid，得到 %v", err)
	} else if strings.Contains(err.Error(), profSecret) {
		t.Errorf("错误泄漏凭据: %v", err)
	}
	if list, _ := store.List(); len(list) != 1 {
		t.Errorf("非法 replace 备份不应清空已有档案: %d", len(list))
	}
}

func TestProfileErrorsRedacted(t *testing.T) {
	store := newFileStore(t)
	cases := []struct {
		name    string
		content string
	}{
		{"非法 URI", "vless://" + profSecret + "@example.com:443?security=tls#x"},
		{"非法端口", "vless://" + profUUID + "@example.com:70000?security=tls&sni=example.com#x"},
		{"未知协议", "wireguard://" + profSecret + "@example.com:51820#x"},
		{"base64 HTML", base64.StdEncoding.EncodeToString([]byte("<html>" + profSecret + "</html>"))},
		{"普通文本", "hello " + profSecret},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := store.Create(Input{Name: "bad", Type: TypeManual, Content: []byte(c.content)})
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("期望 ErrInvalid，得到 %v", err)
			}
			if strings.Contains(err.Error(), profSecret) || strings.Contains(err.Error(), profPBK) {
				t.Errorf("错误泄漏凭据: %v", err)
			}
		})
	}
}

// TestFetchContentBase64AndHTMLBodyFirst 验证远程拉取：
// base64/URI 列表（即使 Content-Type 为 text/html）→ 规范化为 Clash YAML；真正 HTML 仍拒绝。
func TestFetchContentBase64AndHTMLBodyFirst(t *testing.T) {
	body := base64.StdEncoding.EncodeToString([]byte(profSS("r-ss") + "\n" + profVless("r-vless") + "\n"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/b64-html-ct":
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			w.Header().Set("Profile-Update-Interval", "6")
			w.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=3; expire=0")
			_, _ = w.Write([]byte(body))
		case "/uri-html-ct":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(profSS("r-plain") + "\n"))
		case "/html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!DOCTYPE html><html><body>login</body></html>"))
		case "/garbage":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("hello world"))
		}
	}))
	defer server.Close()
	doer := server.Client()
	ctx := context.Background()

	res, err := FetchSubscription(ctx, FetchOptions{Doer: doer, URL: server.URL + "/b64-html-ct", Timeout: time.Second})
	if err != nil {
		t.Fatalf("text/html + base64 应放行: %v", err)
	}
	if res.Meta.IntervalHours != 6 || res.Meta.Userinfo != "upload=1; download=2; total=3; expire=0" {
		t.Errorf("响应头元数据未保留: %+v", res.Meta)
	}
	proxies, _ := decodeProfilesYAML(t, res.Body)
	if names := proxyNames(proxies); len(names) != 2 || names[0] != "r-ss" || names[1] != "r-vless" {
		t.Errorf("远程 base64 未规范化为 Clash: %v", names)
	}

	content, err := FetchContent(ctx, FetchOptions{Doer: doer, URL: server.URL + "/uri-html-ct", Timeout: time.Second})
	if err != nil {
		t.Fatalf("text/html + URI 应放行: %v", err)
	}
	if !strings.Contains(string(content), "proxies:") {
		t.Errorf("远程 URI 未规范化为 Clash: %q", content)
	}

	if _, err := FetchContent(ctx, FetchOptions{Doer: doer, URL: server.URL + "/html", Timeout: time.Second}); !errors.Is(err, ErrInvalid) {
		t.Errorf("真正 HTML 应返回 ErrInvalid，得到 %v", err)
	}
	if _, err := FetchContent(ctx, FetchOptions{Doer: doer, URL: server.URL + "/garbage", Timeout: time.Second}); !errors.Is(err, ErrInvalid) {
		t.Errorf("无法识别内容应返回 ErrInvalid，得到 %v", err)
	}
}
