package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/panel/mock"
	"github.com/cmsolcn/mirage/internal/panel/profiles"
)

func newProfileTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	s := New(Options{Core: mock.New(), Title: "test", Logger: discardLogger(), ProfileStore: profiles.NewMock()})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s.Start(ctx)
	t.Cleanup(s.Close)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func TestProfilesListAndDetail(t *testing.T) {
	ts := newProfileTestServer(t)
	code, body := getJSON(t, ts.URL+"/api/v1/profiles")
	if code != http.StatusOK {
		t.Fatalf("profiles: code=%d", code)
	}
	list, _ := body["profiles"].([]any)
	if len(list) != 1 {
		t.Fatalf("profiles len = %d", len(list))
	}
	first, _ := list[0].(map[string]any)
	if first["id"] != "p-demo0001" || first["type"] != "remote" {
		t.Fatalf("unexpected profile: %v", first)
	}
	if nodeCount, _ := first["node_count"].(float64); nodeCount != 3 {
		t.Fatalf("node_count = %v", first["node_count"])
	}
	subPath, _ := first["sub_path"].(string)
	if !strings.HasPrefix(subPath, "/sub/") {
		t.Fatalf("sub_path = %q", subPath)
	}

	code, detail := getJSON(t, ts.URL+"/api/v1/profiles/p-demo0001")
	if code != http.StatusOK {
		t.Fatalf("detail: code=%d", code)
	}
	nodes, _ := detail["nodes"].([]any)
	if len(nodes) != 3 {
		t.Fatalf("detail nodes = %d", len(nodes))
	}
}

func TestProfileCreateNodesAndDelete(t *testing.T) {
	ts := newProfileTestServer(t)
	create := map[string]any{
		"name": "手动订阅",
		"type": "manual",
		"content": "proxies:\n" +
			"  - name: m1\n    type: vless\n    server: 127.0.0.1\n    port: 443\n" +
			"  - name: m2\n    type: trojan\n    server: 127.0.0.1\n    port: 443\n    password: x\n",
	}
	code, created := postJSON(t, ts.URL+"/api/v1/profiles", create)
	if code != http.StatusCreated {
		t.Fatalf("create: code=%d body=%v", code, created)
	}
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("missing id: %v", created)
	}

	importPayload := map[string]any{
		"yaml": "- name: m3\n  type: ss\n  server: 127.0.0.1\n  port: 8388\n  cipher: aes-128-gcm\n  password: x\n",
	}
	code, result := postJSON(t, ts.URL+"/api/v1/profiles/"+id+"/nodes", importPayload)
	if code != http.StatusOK || result["added"].(float64) != 1 || result["node_count"].(float64) != 3 {
		t.Fatalf("import: code=%d body=%v", code, result)
	}

	duplicate := map[string]any{"yaml": "- name: m1\n  type: vless\n  server: 127.0.0.1\n  port: 443\n"}
	code, _ = postJSON(t, ts.URL+"/api/v1/profiles/"+id+"/nodes", duplicate)
	if code != http.StatusConflict {
		t.Fatalf("duplicate import code = %d，期望 409", code)
	}

	resp, err := http.Get(ts.URL + "/api/v1/profiles/" + id + "/nodes/export?format=json")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(strings.TrimSpace(string(data)), "[") {
		t.Fatalf("export code=%d body=%q", resp.StatusCode, data)
	}

	code, removed := getJSON(t, ts.URL+"/api/v1/profiles/"+id)
	if code != http.StatusOK || removed["node_count"].(float64) != 3 {
		t.Fatalf("get after import: %d %v", code, removed)
	}

	deletePath := ts.URL + "/api/v1/profiles/" + id
	req, _ := http.NewRequest(http.MethodDelete, deletePath, nil)
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNoContent {
		t.Fatalf("delete code = %d", resp2.StatusCode)
	}
	code, _ = getJSON(t, deletePath)
	if code != http.StatusNotFound {
		t.Fatalf("get deleted code = %d", code)
	}
}

func TestProfilePublicSubscription(t *testing.T) {
	ts := newProfileTestServer(t)
	resp, err := http.Get(ts.URL + "/sub/00112233445566778899aabb")
	if err != nil {
		t.Fatalf("sub: %v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(data), "proxies:") {
		t.Fatalf("sub code=%d body=%q", resp.StatusCode, data)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "yaml") {
		t.Fatalf("sub content-type = %q", ct)
	}
	resp2, err := http.Get(ts.URL + "/sub/ffffffffffffffffffffffffffffffff")
	if err != nil {
		t.Fatalf("bad sub: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("bad token code = %d", resp2.StatusCode)
	}
}

func TestProfilesUnsupported501(t *testing.T) {
	s := New(Options{Core: mock.New(), Title: "test", Logger: discardLogger()})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s.Start(ctx)
	t.Cleanup(s.Close)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	code, body := getJSON(t, ts.URL+"/api/v1/profiles")
	if code != http.StatusNotImplemented {
		t.Fatalf("code = %d body=%v", code, body)
	}
}

func TestProfileUpdateAndRefreshErrors(t *testing.T) {
	ts := newProfileTestServer(t)
	update := map[string]any{"name": "改名"}
	body, _ := json.Marshal(update)
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/profiles/p-demo0001", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch code = %d", resp.StatusCode)
	}

	// mock 订阅 URL 不可达：刷新应返回 502，且不影响已有快照。
	code, refreshed := postJSON(t, ts.URL+"/api/v1/profiles/p-demo0001/refresh", map[string]any{})
	if code != http.StatusBadGateway {
		t.Fatalf("refresh code = %d body=%v", code, refreshed)
	}
	code, detail := getJSON(t, ts.URL+"/api/v1/profiles/p-demo0001")
	if code != http.StatusOK || detail["node_count"].(float64) != 3 {
		t.Fatalf("detail after failed refresh: %d %v", code, detail)
	}
}

func TestProfilesUsage(t *testing.T) {
	ts := newProfileTestServer(t)
	code, body := getJSON(t, ts.URL+"/api/v1/profiles")
	if code != http.StatusOK {
		t.Fatalf("profiles: code=%d", code)
	}
	list, _ := body["profiles"].([]any)
	first, _ := list[0].(map[string]any)
	usage, _ := first["usage"].(map[string]any)
	if usage == nil || usage["total"].(float64) <= 0 || usage["expire"].(float64) <= 0 {
		t.Fatalf("usage = %v", first["usage"])
	}
	if usage["upload"].(float64) <= 0 || usage["download"].(float64) <= 0 {
		t.Fatalf("usage rates = %v", usage)
	}

	// 手动订阅没有 userinfo，不应带 usage 字段。
	create := map[string]any{
		"name":    "手动",
		"type":    "manual",
		"content": "proxies:\n  - name: m1\n    type: vless\n    server: 127.0.0.1\n    port: 443\n",
	}
	code, created := postJSON(t, ts.URL+"/api/v1/profiles", create)
	if code != http.StatusCreated {
		t.Fatalf("create: code=%d body=%v", code, created)
	}
	if _, ok := created["usage"]; ok {
		t.Fatalf("manual profile should not have usage: %v", created["usage"])
	}
}
