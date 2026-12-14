package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/cmsolcn/mirage/internal/panel/core"
	"testing"
)

// doJSONReq 发送 JSON 请求并返回状态码与解析后的响应。
func doJSONReq(t *testing.T, method, url, body string) (int, map[string]any, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = bytes.NewReader([]byte(body))
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("构造请求: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, raw
}

func TestCloseOneConnection(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	status, _, _ := doJSONReq(t, http.MethodDelete, ts.URL+"/api/v1/connections/mock-1", "")
	if status != http.StatusNoContent {
		t.Fatalf("关闭连接状态码 = %d，期望 204", status)
	}
	_, out := getJSON(t, ts.URL+"/api/v1/connections")
	conns, _ := out["connections"].([]any)
	if len(conns) != 1 {
		t.Errorf("关闭 1 条后剩余 %d，期望 1", len(conns))
	}
}

func TestCloseAllConnections(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	status, _, _ := doJSONReq(t, http.MethodDelete, ts.URL+"/api/v1/connections", "")
	if status != http.StatusNoContent {
		t.Fatalf("关闭全部状态码 = %d，期望 204", status)
	}
	_, out := getJSON(t, ts.URL+"/api/v1/connections")
	conns, _ := out["connections"].([]any)
	if len(conns) != 0 {
		t.Errorf("关闭全部后剩余 %d，期望 0", len(conns))
	}
}

func TestSelectProxy(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	status, _, raw := doJSONReq(t, http.MethodPut, ts.URL+"/api/v1/proxies/PROXY", `{"name":"node-b"}`)
	if status != http.StatusNoContent {
		t.Fatalf("切换状态码 = %d，期望 204，body=%s", status, raw)
	}
	_, out := getJSON(t, ts.URL+"/api/v1/proxies")
	proxies, _ := out["proxies"].([]any)
	found := false
	for _, item := range proxies {
		p, _ := item.(map[string]any)
		if p["name"] == "PROXY" {
			found = true
			if p["now"] != "node-b" {
				t.Errorf("PROXY.now = %v，期望 node-b", p["now"])
			}
		}
	}
	if !found {
		t.Fatal("响应中找不到 PROXY 分组")
	}

	status, out, _ = doJSONReq(t, http.MethodPut, ts.URL+"/api/v1/proxies/NOPE", `{"name":"node-b"}`)
	if status != http.StatusInternalServerError {
		t.Errorf("未知分组状态码 = %d，期望 500", status)
	}
	if out["error"] == nil {
		t.Errorf("未知分组应返回可读 error")
	}
}

func TestProxyDelay(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	status, out, _ := doJSONReq(t, http.MethodGet, ts.URL+"/api/v1/proxies/node-a/delay?timeout=3000", "")
	if status != http.StatusOK {
		t.Fatalf("测速状态码 = %d，期望 200", status)
	}
	delay, _ := out["delay"].(float64)
	if delay <= 0 {
		t.Errorf("delay = %v，期望正数", out["delay"])
	}

	status, out, _ = doJSONReq(t, http.MethodGet, ts.URL+"/api/v1/proxies/ghost/delay", "")
	if status != http.StatusOK || out["error"] == nil {
		t.Errorf("未知节点应 200 且带 error，得到 %d %v", status, out)
	}
}

func TestProviders(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	_, out := getJSON(t, ts.URL+"/api/v1/providers")
	providers, _ := out["providers"].([]any)
	if len(providers) != 1 {
		t.Fatalf("providers 数 = %d，期望 1", len(providers))
	}
	p, _ := providers[0].(map[string]any)
	if p["name"] != "mock-sub" || p["proxy_count"].(float64) != 2 {
		t.Errorf("provider = %v", p)
	}

	if status, _, _ := doJSONReq(t, http.MethodPut, ts.URL+"/api/v1/providers/mock-sub", ""); status != http.StatusNoContent {
		t.Errorf("更新 provider 状态码 = %d，期望 204", status)
	}
	if status, _, _ := doJSONReq(t, http.MethodGet, ts.URL+"/api/v1/providers/mock-sub/healthcheck", ""); status != http.StatusNoContent {
		t.Errorf("健康检查状态码 = %d，期望 204", status)
	}
}

func TestRulesDisable(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	if status, _, raw := doJSONReq(t, http.MethodPatch, ts.URL+"/api/v1/rules/disable", `{"0":true}`); status != http.StatusNoContent {
		t.Fatalf("禁用规则状态码 = %d，期望 204，body=%s", status, raw)
	}
	_, out := getJSON(t, ts.URL+"/api/v1/rules")
	rules, _ := out["rules"].([]any)
	first, _ := rules[0].(map[string]any)
	if first["disabled"] != true {
		t.Errorf("rules[0].disabled = %v，期望 true", first["disabled"])
	}

	if status, _, _ := doJSONReq(t, http.MethodPatch, ts.URL+"/api/v1/rules/disable", `{"x":true}`); status != http.StatusBadRequest {
		t.Errorf("非法下标状态码 = %d，期望 400", status)
	}
}

func TestConfigsPatchLogLevel(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	if status, _, raw := doJSONReq(t, http.MethodPatch, ts.URL+"/api/v1/configs", `{"log-level":"debug"}`); status != http.StatusNoContent {
		t.Fatalf("log-level 更新状态码 = %d，期望 204，body=%s", status, raw)
	}
	_, out := getJSON(t, ts.URL+"/api/v1/config")
	if out["log-level"] != "debug" {
		t.Errorf("config.log-level = %v，期望 debug", out["log-level"])
	}

	if status, _, _ := doJSONReq(t, http.MethodPatch, ts.URL+"/api/v1/configs", `{"mode":"global"}`); status != http.StatusBadRequest {
		t.Errorf("非 log-level 键状态码 = %d，期望 400", status)
	}
	if status, out, _ := doJSONReq(t, http.MethodPatch, ts.URL+"/api/v1/configs", `{"log-level":"bogus"}`); status != http.StatusInternalServerError || out["error"] == nil {
		t.Errorf("非法级别应 500 且带 error，得到 %d %v", status, out)
	}
}

type fakeProviderDetailCore struct {
	core.Core
	detail *core.ProviderDetail
	err    error
}

func (f fakeProviderDetailCore) ProviderDetail(context.Context, string) (*core.ProviderDetail, error) {
	return f.detail, f.err
}

func TestProviderDetail(t *testing.T) {
	srv := New(Options{Core: fakeProviderDetailCore{detail: &core.ProviderDetail{
		Name:        "mock-sub",
		Type:        "Proxy",
		VehicleType: "HTTP",
		Proxies:     []core.ProviderProxy{{Name: "node-a", Type: "Vless", Alive: true, Delay: 42}},
	}}})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/v1/providers/mock-sub")
	if err != nil {
		t.Fatalf("GET provider detail: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var got core.ProviderDetail
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Name != "mock-sub" || len(got.Proxies) != 1 || got.Proxies[0].Name != "node-a" {
		t.Fatalf("unexpected detail: %+v", got)
	}

	// 不支持该能力的 core 返回 501。
	srv2 := New(Options{Core: fakeNoProviderCore{}})
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	resp2, err := http.Get(ts2.URL + "/api/v1/providers/mock-sub")
	if err != nil {
		t.Fatalf("GET unsupported: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotImplemented {
		t.Fatalf("unsupported status = %d, want 501", resp2.StatusCode)
	}
}

type fakeNoProviderCore struct{ core.Core }
