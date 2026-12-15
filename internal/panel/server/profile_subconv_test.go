package server

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/panel/profiles"
)

const (
	srvUUID   = "00000000-0000-0000-0000-000000000000"
	srvPBK    = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srvSecret = "SRV-SECRET-9f2a"
)

func srvSS(name string) string {
	return "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:"+srvSecret+"@ss.example.com:8388")) + "#" + name
}

func srvVless(name string) string {
	return "vless://" + srvUUID + "@vless.example.com:443?encryption=none&flow=xtls-rprx-vision&fp=chrome&pbk=" + srvPBK +
		"&security=reality&sid=0123456789abcdef&sni=www.example.com&type=tcp#" + name
}

func srvTrojan(name string) string {
	return "trojan://" + srvSecret + "@trojan.example.com:443?sni=trojan.example.com&type=tcp#" + name
}

func srvProxies(t *testing.T, content []byte) []any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal(content, &doc); err != nil {
		t.Fatalf("订阅内容不是合法 YAML: %v", err)
	}
	proxies, _ := doc["proxies"].([]any)
	return proxies
}

// fakeSub 是可在测试中切换正文与 Content-Type 的假订阅服务。
type fakeSub struct {
	mu          sync.Mutex
	body        string
	contentType string
}

func (f *fakeSub) set(body, contentType string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.body = body
	f.contentType = contentType
}

func (f *fakeSub) handler(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	body, ct := f.body, f.contentType
	f.mu.Unlock()
	if ct == "" {
		ct = "text/plain"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Profile-Update-Interval", "6")
	w.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=100; expire=0")
	_, _ = w.Write([]byte(body))
}

// TestProfileRemoteBase64Subscription 覆盖真实 E2E 形态：
// 假订阅返回 base64(ss+vless reality+trojan) 且 Content-Type 为 text/html（需按 body 放行），
// 面板远程创建后存为 Clash YAML，内置 /sub/{token} 输出可用 YAML。
func TestProfileRemoteBase64Subscription(t *testing.T) {
	sub := &fakeSub{}
	body := strings.Join([]string{srvSS("remote-ss"), srvVless("remote-vless"), srvTrojan("remote-trojan")}, "\n") + "\n"
	sub.set(base64.StdEncoding.EncodeToString([]byte(body)), "text/html; charset=UTF-8")
	subSrv := httptest.NewServer(http.HandlerFunc(sub.handler))
	defer subSrv.Close()

	ts := newProfileTestServer(t)
	code, created := postJSON(t, ts.URL+"/api/v1/profiles", map[string]any{
		"name": "远程 base64", "type": "remote", "url": subSrv.URL + "/sub",
	})
	if code != http.StatusCreated {
		t.Fatalf("create: code=%d body=%v", code, created)
	}
	if got, _ := created["node_count"].(float64); got != 3 {
		t.Fatalf("node_count = %v，期望 3", created["node_count"])
	}
	if got, _ := created["interval_hours"].(float64); got != 6 {
		t.Fatalf("interval_hours = %v，期望 6（响应头）", created["interval_hours"])
	}
	id, _ := created["id"].(string)
	subPath, _ := created["sub_path"].(string)
	if id == "" || !strings.HasPrefix(subPath, "/sub/") {
		t.Fatalf("created = %v", created)
	}

	// 内置订阅输出必须是可直接加载的 Clash YAML（含 3 节点 + 分组 + 规则）。
	resp, err := http.Get(ts.URL + subPath)
	if err != nil {
		t.Fatalf("内置订阅: %v", err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "yaml") {
		t.Fatalf("内置订阅 code=%d ct=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	proxies := srvProxies(t, data)
	if len(proxies) != 3 {
		t.Fatalf("内置订阅 proxies = %d，期望 3", len(proxies))
	}
	var vless map[string]any
	for _, item := range proxies {
		node, _ := item.(map[string]any)
		if node["name"] == "remote-vless" {
			vless = node
		}
	}
	if vless == nil || vless["reality-opts"] == nil || vless["client-fingerprint"] != "chrome" {
		t.Errorf("vless reality 字段缺失: %#v", vless)
	}
	if !strings.Contains(string(data), "proxy-groups:") || !strings.Contains(string(data), "MATCH,PROXY") {
		t.Errorf("规范化内容缺少默认分组/规则")
	}

	// 刷新：改为明文 URI 列表（2 节点）→ 快照更新，节点数变化。
	sub.set(strings.Join([]string{srvVless("refreshed-vless"), srvSS("refreshed-ss")}, "\n")+"\n", "text/plain")
	code, refreshed := postJSON(t, ts.URL+"/api/v1/profiles/"+id+"/refresh", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("refresh: code=%d body=%v", code, refreshed)
	}
	if got, _ := refreshed["node_count"].(float64); got != 2 {
		t.Fatalf("refresh node_count = %v，期望 2", refreshed["node_count"])
	}
	if got, _ := refreshed["interval_hours"].(float64); got != 6 {
		t.Fatalf("refresh interval_hours = %v", refreshed["interval_hours"])
	}

	// 节点导入：URI 行；重名冲突 409；replace 覆盖。
	code, added := postJSON(t, ts.URL+"/api/v1/profiles/"+id+"/nodes", map[string]any{
		"yaml": srvTrojan("imported-uri") + "\n",
	})
	if code != http.StatusOK {
		t.Fatalf("add URI nodes: code=%d body=%v", code, added)
	}
	if got, _ := added["added"].(float64); got != 1 {
		t.Fatalf("added = %v，期望 1", added["added"])
	}
	if got, _ := added["node_count"].(float64); got != 3 {
		t.Fatalf("node_count = %v，期望 3", added["node_count"])
	}
	code, _ = postJSON(t, ts.URL+"/api/v1/profiles/"+id+"/nodes", map[string]any{
		"yaml": srvVless("refreshed-vless") + "\n",
	})
	if code != http.StatusConflict {
		t.Fatalf("重名导入 code = %d，期望 409", code)
	}
	code, replaced := postJSON(t, ts.URL+"/api/v1/profiles/"+id+"/nodes", map[string]any{
		"yaml": srvVless("refreshed-vless") + "\n", "replace": true,
	})
	if code != http.StatusOK || replaced["replaced"].(float64) != 1 {
		t.Fatalf("替换导入: code=%d body=%v", code, replaced)
	}
}

// TestProfileManualAndBackupURIContent 覆盖手动粘贴 URI 列表与备份导入 URI 内容。
func TestProfileManualAndBackupURIContent(t *testing.T) {
	ts := newProfileTestServer(t)

	code, created := postJSON(t, ts.URL+"/api/v1/profiles", map[string]any{
		"name": "手动 URI", "type": "manual",
		"content": srvSS("manual-ss") + "\n" + srvVless("manual-vless") + "\n",
	})
	if code != http.StatusCreated {
		t.Fatalf("manual create: code=%d body=%v", code, created)
	}
	if got, _ := created["node_count"].(float64); got != 2 {
		t.Fatalf("manual node_count = %v", created["node_count"])
	}
	id, _ := created["id"].(string)
	// 导出节点（JSON）应含 2 个规范化节点。
	resp, err := http.Get(ts.URL + "/api/v1/profiles/" + id + "/nodes/export?format=json")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var nodes []map[string]any
	if err := json.Unmarshal(data, &nodes); err != nil || len(nodes) != 2 {
		t.Fatalf("export nodes = %d err=%v", len(nodes), err)
	}

	// 备份导入含 URI 内容的档案 → 存为 Clash YAML。
	bundle := profiles.Bundle{
		Schema: profiles.BundleSchema, Kind: profiles.BundleKind,
		Profiles: []profiles.BundleProfile{{
			Name: "备份 URI", Type: profiles.TypeManual,
			Content: base64.StdEncoding.EncodeToString([]byte(srvVless("backup-vless") + "\n")),
		}},
	}
	code, imported := postJSON(t, ts.URL+"/api/v1/backup/import?mode=merge", bundle)
	if code != http.StatusOK || imported["imported"].(float64) != 1 {
		t.Fatalf("backup import: code=%d body=%v", code, imported)
	}
	code, list := getJSON(t, ts.URL+"/api/v1/profiles")
	if code != http.StatusOK {
		t.Fatalf("list: %d", code)
	}
	items, _ := list["profiles"].([]any)
	found := false
	for _, item := range items {
		p, _ := item.(map[string]any)
		if p["name"] == "备份 URI" && p["node_count"].(float64) == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("备份导入的 URI 档案未正确规范化: %v", items)
	}
}

// TestProfileURIContentErrors 覆盖错误映射：非法内容 400/ErrInvalid 且不泄凭据；远程拉取失败语义不变。
func TestProfileURIContentErrors(t *testing.T) {
	ts := newProfileTestServer(t)
	badSecret := "BAD-SECRET-9f2a"
	badInputs := []string{
		"<html><body>login</body></html>",
		"vless://" + badSecret + "@example.com:443?security=tls#x",
		"wireguard://" + badSecret + "@example.com:51820#x",
		"hello world " + badSecret,
	}
	for _, input := range badInputs {
		code, body := postJSON(t, ts.URL+"/api/v1/profiles", map[string]any{
			"name": "bad", "type": "manual", "content": input,
		})
		if code != http.StatusBadRequest {
			t.Errorf("非法内容 code = %d，期望 400（body=%v）", code, body)
		}
		msg, _ := body["error"].(string)
		if strings.Contains(msg, badSecret) {
			t.Errorf("错误泄漏凭据: %q", msg)
		}
	}

	// 远程返回无法识别内容 → 400（内容无效），不是 502。
	badSub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("hello world " + badSecret))
	}))
	defer badSub.Close()
	code, body := postJSON(t, ts.URL+"/api/v1/profiles", map[string]any{
		"name": "bad remote", "type": "remote", "url": badSub.URL + "/sub",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("远程非法内容 code = %d，期望 400（body=%v）", code, body)
	}
	if msg, _ := body["error"].(string); strings.Contains(msg, badSecret) {
		t.Errorf("错误泄漏凭据: %q", msg)
	}

	// 远程拉取失败（不可达）→ 502 语义不变。
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "fail", http.StatusBadGateway)
	}))
	deadURL := dead.URL
	dead.Close()
	code, _ = postJSON(t, ts.URL+"/api/v1/profiles", map[string]any{
		"name": "dead", "type": "remote", "url": deadURL + "/sub",
	})
	if code != http.StatusBadGateway {
		t.Fatalf("远程不可达 code = %d，期望 502", code)
	}
}
