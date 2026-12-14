package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRuntimeConfigEndpoint(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	status, out := getJSON(t, ts.URL+"/api/v1/configs/runtime")
	if status != http.StatusOK {
		t.Fatalf("运行配置状态码 = %d，期望 200", status)
	}
	cfg, ok := out["config"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 config 对象: %v", out)
	}
	if cfg["mode"] != "rule" {
		t.Errorf("mode = %v，期望 rule", cfg["mode"])
	}
	if _, ok := cfg["mixed-port"]; !ok {
		t.Errorf("缺少 mixed-port")
	}
	tun, ok := cfg["tun"].(map[string]any)
	if !ok || tun["enable"] != false {
		t.Errorf("tun = %v，期望 {enable:false}", cfg["tun"])
	}
	if _, ok := cfg["secret"]; ok {
		t.Errorf("运行配置不应包含 secret")
	}
}

func TestRuntimeConfigPatch(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	status, _, raw := doJSONReq(t, http.MethodPatch, ts.URL+"/api/v1/configs/runtime",
		`{"mode":"global","mixed-port":17891,"allow-lan":true,"log-level":"debug"}`)
	if status != http.StatusNoContent {
		t.Fatalf("PATCH 运行配置 = %d（%s），期望 204", status, raw)
	}
	_, out := getJSON(t, ts.URL+"/api/v1/configs/runtime")
	cfg := out["config"].(map[string]any)
	if cfg["mode"] != "global" || cfg["log-level"] != "debug" {
		t.Errorf("补丁未生效: %v", cfg)
	}
	if port, ok := cfg["mixed-port"].(float64); !ok || int(port) != 17891 {
		t.Errorf("mixed-port = %v，期望 17891", cfg["mixed-port"])
	}
	if allow, ok := cfg["allow-lan"].(bool); !ok || !allow {
		t.Errorf("allow-lan = %v，期望 true", cfg["allow-lan"])
	}
}

func TestRuntimeConfigPatchRejects(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	cases := []string{
		`{"unknown-key":1}`,
		`{"mode":"bogus"}`,
		`{"mixed-port":70000}`,
		`{"mixed-port":"7891"}`,
		`{"tun":{"enable":true,"stack":"gvisor"}}`,
		`{}`,
		`not-json`,
	}
	for _, body := range cases {
		status, _, raw := doJSONReq(t, http.MethodPatch, ts.URL+"/api/v1/configs/runtime", body)
		if status != http.StatusBadRequest {
			t.Errorf("PATCH %s 状态码 = %d（%s），期望 400", body, status, raw)
		}
	}
}

func TestGroupDelayEndpoint(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	status, out := getJSON(t, ts.URL+"/api/v1/groups/PROXY/delay?timeout=3000")
	if status != http.StatusOK {
		t.Fatalf("分组测速状态码 = %d，期望 200", status)
	}
	delays, ok := out["delays"].(map[string]any)
	if !ok || len(delays) == 0 {
		t.Fatalf("delays = %v", out["delays"])
	}
	if delays["DIRECT"] != float64(12) {
		t.Errorf("DIRECT 延迟 = %v，期望 12", delays["DIRECT"])
	}
}

func TestRuleProvidersEndpoints(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	status, out := getJSON(t, ts.URL+"/api/v1/rule-providers")
	if status != http.StatusOK {
		t.Fatalf("规则 provider 状态码 = %d，期望 200", status)
	}
	providers, ok := out["providers"].([]any)
	if !ok || len(providers) != 2 {
		t.Fatalf("providers = %v，期望 2 个", out["providers"])
	}

	status, _, raw := doJSONReq(t, http.MethodPut, ts.URL+"/api/v1/rule-providers/geosite-cn", "")
	if status != http.StatusNoContent {
		t.Fatalf("更新规则 provider = %d（%s），期望 204", status, raw)
	}
}

func TestCacheFlushEndpoints(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	for _, path := range []string{"/api/v1/cache/fakeip/flush", "/api/v1/cache/dns/flush"} {
		status, _, raw := doJSONReq(t, http.MethodPost, ts.URL+path, "")
		if status != http.StatusNoContent {
			t.Errorf("POST %s = %d（%s），期望 204", path, status, raw)
		}
	}
}
