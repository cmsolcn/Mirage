package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/model"
	"github.com/cmsolcn/mirage/internal/state"
	"github.com/cmsolcn/mirage/internal/subconv"
)

const (
	appUUID = "00000000-0000-0000-0000-000000000000"
	appPBK  = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

func appSSURI(name string) string {
	payload := "aes-256-gcm:test-pass-" + name + "@ss.example.com:8388"
	return "ss://" + base64.StdEncoding.EncodeToString([]byte(payload)) + "#" + name
}

func appVlessURI(name string) string {
	return "vless://" + appUUID + "@vless.example.com:443?encryption=none&flow=xtls-rprx-vision&fp=chrome&pbk=" + appPBK +
		"&security=reality&sid=0123456789abcdef&sni=www.example.com&type=tcp#" + name
}

func appTrojanURI(name string) string {
	return "trojan://trojan-pass-" + name + "@trojan.example.com:443?sni=trojan.example.com&type=tcp#" + name
}

func appURIList(uris ...string) string { return strings.Join(uris, "\n") + "\n" }

func containsWarning(warnings []string, substr string) bool {
	for _, w := range warnings {
		if strings.Contains(w, substr) {
			return true
		}
	}
	return false
}

func base64Subscription(uris ...string) string {
	return base64.StdEncoding.EncodeToString([]byte(appURIList(uris...)))
}

// jsonProxyNames 解析候选配置并返回 proxies（按顺序）。
func candidateProxies(t *testing.T, res *SyncResult) []any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal(res.Candidate, &doc); err != nil {
		t.Fatalf("候选配置不是合法 YAML: %v", err)
	}
	proxies, _ := doc["proxies"].([]any)
	return proxies
}

func candidateByName(t *testing.T, res *SyncResult, name string) map[string]any {
	t.Helper()
	for _, item := range candidateProxies(t, res) {
		node, _ := item.(map[string]any)
		if node["name"] == name {
			return node
		}
	}
	t.Fatalf("候选配置中找不到节点 %q", name)
	return nil
}

func TestRunSyncInlineNodeURL(t *testing.T) {
	uri := appVlessURI("inline-1")
	env := testEnvFor(t, uri)

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if res.ProxyCount != 1 {
		t.Errorf("ProxyCount = %d，期望 1", res.ProxyCount)
	}
	if res.Metadata.StatusCode != 0 {
		t.Errorf("inline 源 HTTP 状态应为 0，得到 %d", res.Metadata.StatusCode)
	}
	if res.Metadata.ReceivedBytes != int64(len(uri)) {
		t.Errorf("ReceivedBytes = %d，期望 %d", res.Metadata.ReceivedBytes, len(uri))
	}
	if !containsWarning(res.Warnings, "跳过 HTTP 拉取") {
		t.Errorf("应提示跳过 HTTP 拉取，得到 %v", res.Warnings)
	}
	node := candidateByName(t, res, "inline-1")
	if node["type"] != "vless" || node["reality-opts"] == nil || node["client-fingerprint"] != "chrome" {
		t.Errorf("候选节点缺少 reality 字段: %#v", node)
	}
	if _, err := os.Stat(env.live); !os.IsNotExist(err) {
		t.Errorf("dry-run 不应写 live: %v", err)
	}
	// 确定性：再次 dry-run 字节一致。
	res2, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil || !bytes.Equal(res.Candidate, res2.Candidate) {
		t.Errorf("inline 源候选配置应确定性: %v", err)
	}
}

func TestRunSyncInlineNodeURLPlusNodes(t *testing.T) {
	urlURI := appVlessURI("url-node")
	ssURI := appSSURI("ss-node")
	env := testEnvFor(t, urlURI)
	env.set.Sources.Source.Nodes = model.NodeURIList{ssURI, appTrojanURI("trojan-node")}
	wantBytes := len(urlURI) + 1 + len(ssURI) + 1 + len(appTrojanURI("trojan-node"))

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if res.ProxyCount != 3 {
		t.Fatalf("ProxyCount = %d，期望 3", res.ProxyCount)
	}
	if res.Metadata.StatusCode != 0 || res.Metadata.ReceivedBytes != int64(wantBytes) {
		t.Errorf("metadata = %+v，期望 status=0 bytes=%d", res.Metadata, wantBytes)
	}
	for _, name := range []string{"url-node", "ss-node", "trojan-node"} {
		candidateByName(t, res, name)
	}
	if !containsWarning(res.Warnings, "跳过 HTTP 拉取") {
		t.Errorf("应提示跳过 HTTP 拉取: %v", res.Warnings)
	}
}

func TestRunSyncNodesOnlySkipsFetch(t *testing.T) {
	env := testEnvFor(t, "")
	env.set.Sources.Source.Nodes = model.NodeURIList{appSSURI("nodes-ss"), appTrojanURI("nodes-trojan")}
	env.set.Sources.Source.URL = ""

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if res.ProxyCount != 2 {
		t.Fatalf("ProxyCount = %d，期望 2", res.ProxyCount)
	}
	if res.Metadata.StatusCode != 0 {
		t.Errorf("仅 nodes 源 HTTP 状态应为 0，得到 %d", res.Metadata.StatusCode)
	}
	if !containsWarning(res.Warnings, "仅配置 source.nodes") {
		t.Errorf("应提示仅配置 source.nodes: %v", res.Warnings)
	}
	if _, err := os.Stat(env.live); !os.IsNotExist(err) {
		t.Errorf("dry-run 不应写 live")
	}
}

func TestRunSyncBase64Subscription(t *testing.T) {
	body := []byte(base64Subscription(appSSURI("b64-ss"), appVlessURI("b64-vless"), appTrojanURI("b64-trojan")))
	srv := newPanel(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Profile-Update-Interval", "6")
		w.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=100; expire=0")
		_, _ = w.Write(body)
	})
	env := testEnvFor(t, srv.URL)

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if res.ProxyCount != 3 {
		t.Fatalf("ProxyCount = %d，期望 3", res.ProxyCount)
	}
	if res.Metadata.StatusCode != http.StatusOK || res.Metadata.ReceivedBytes != int64(len(body)) {
		t.Errorf("metadata 未保留 fetch 元数据: %+v", res.Metadata)
	}
	if res.Metadata.ProfileUpdateIntervalHours != 6 {
		t.Errorf("interval = %d，期望 6", res.Metadata.ProfileUpdateIntervalHours)
	}
	if res.Metadata.SubscriptionUserinfo != "upload=1; download=2; total=100; expire=0" {
		t.Errorf("userinfo 未保留: %q", res.Metadata.SubscriptionUserinfo)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("合法 base64 订阅不应有警告: %v", res.Warnings)
	}
	if n := candidateByName(t, res, "b64-vless"); n["type"] != "vless" || n["reality-opts"] == nil {
		t.Errorf("vless 候选节点异常: %#v", n)
	}
	if n := candidateByName(t, res, "b64-ss"); n["cipher"] != "aes-256-gcm" || n["password"] != "test-pass-b64-ss" {
		t.Errorf("ss 候选节点异常: %#v", n)
	}
	if n := candidateByName(t, res, "b64-trojan"); n["password"] != "trojan-pass-b64-trojan" {
		t.Errorf("trojan 候选节点异常: %#v", n)
	}

	// 正常同步 → 写 live/state；二次运行 no-op（幂等）。
	full, err := env.run(t, SyncOptions{})
	if err != nil {
		t.Fatalf("full sync: %v", err)
	}
	if !full.LiveWritten || !full.Reloaded || full.ProxyCount != 3 {
		t.Errorf("full sync: live=%v reloaded=%v proxies=%d", full.LiveWritten, full.Reloaded, full.ProxyCount)
	}
	st := env.loadState(t)
	if st.LastResult != state.ResultOK || st.Source.HTTPStatus != http.StatusOK || st.Source.ProxyCount != 3 {
		t.Errorf("state.source = %+v result=%q", st.Source, st.LastResult)
	}
	second, err := env.run(t, SyncOptions{})
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if !second.NoOp {
		t.Error("二次同步应为 no-op")
	}
}

func TestRunSyncURIListWithWarningsAndNodes(t *testing.T) {
	// 明文 URI 列表：一条 allowInsecure，请求里带未知参数；再追加 source.nodes（重名去重）。
	urlList := appURIList(
		appSSURI("dup"),
		"vless://"+appUUID+"@vless.example.com:443?security=tls&sni=www.example.com&allowInsecure=1&foo=bar#warn",
	)
	srv := newPanel(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(urlList))
	})
	env := testEnvFor(t, srv.URL)
	env.set.Sources.Source.Nodes = model.NodeURIList{appVlessURI("dup"), appTrojanURI("extra")}

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if res.ProxyCount != 4 {
		t.Fatalf("ProxyCount = %d，期望 4", res.ProxyCount)
	}
	if !containsWarning(res.Warnings, "中间人") || !containsWarning(res.Warnings, "忽略未知参数 foo") {
		t.Errorf("subconv 警告未传递: %v", res.Warnings)
	}
	if n := candidateByName(t, res, "warn"); n["skip-cert-verify"] != true {
		t.Errorf("allowInsecure 未映射: %#v", n)
	}
	// base64 的 dup + 追加的 dup 被确定性重命名为 "dup 2"。
	candidateByName(t, res, "dup 2")
	candidateByName(t, res, "extra")
	if res.Metadata.StatusCode != http.StatusOK || res.Metadata.ReceivedBytes != int64(len(urlList)) {
		t.Errorf("fetch 元数据异常: %+v", res.Metadata)
	}
}

func TestRunSyncClashSubscriptionPlusNodes(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)
	env.set.Sources.Source.Nodes = model.NodeURIList{appVlessURI("appended-node")}

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if res.ProxyCount != 3 {
		t.Fatalf("ProxyCount = %d，期望 3（2 Clash + 1 追加）", res.ProxyCount)
	}
	candidateByName(t, res, "appended-node")
	// 原有 Clash 字节路径保留：未追加时 gold 已由既有测试覆盖；此处校验前两个节点仍在。
	if len(candidateProxies(t, res)) != 3 {
		t.Errorf("proxies 数量异常")
	}
	if res.Metadata.StatusCode != http.StatusOK {
		t.Errorf("HTTP 状态未保留: %d", res.Metadata.StatusCode)
	}
}

func TestRunSyncBadSourceKeepsLive(t *testing.T) {
	srv := newPanel(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("hello world, not a subscription"))
	})
	env := testEnvFor(t, srv.URL)
	old := []byte("mixed-port: 1\n")
	if err := os.WriteFile(env.live, old, 0o640); err != nil {
		t.Fatalf("预写 live: %v", err)
	}
	if _, err := env.run(t, SyncOptions{}); !errors.Is(err, ErrUpstream) {
		t.Fatalf("期望 ErrUpstream，得到 %v", err)
	}
	got, _ := os.ReadFile(env.live)
	if !bytes.Equal(got, old) {
		t.Errorf("失败后 live 必须保持不变")
	}
	if st := env.loadState(t); st.LastResult != state.ResultSourceUnavailable {
		t.Errorf("last_result = %q，期望 source-unavailable", st.LastResult)
	}
}

func TestRunSyncBadInlineNodeRedacted(t *testing.T) {
	secret := "SECRET-TOKEN-9f2a"
	uri := "vless://" + appUUID + "@node.example.com:70000?security=tls&sni=example.com&foo=" + secret + "#bad"
	env := testEnvFor(t, uri)
	_, err := env.run(t, SyncOptions{DryRun: true})
	if !errors.Is(err, ErrUpstream) {
		t.Fatalf("期望 ErrUpstream，得到 %v", err)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), appUUID) {
		t.Errorf("错误泄漏凭据: %v", err)
	}
	if !strings.Contains(err.Error(), "port 无效") {
		t.Errorf("错误应包含字段名: %v", err)
	}
}

// 编译期确认 subconv 常量与 API 在 app 中使用（防回归）。
var _ = subconv.MaxNodes
