package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/panel/configstore"
	"github.com/cmsolcn/mirage/internal/panel/mock"
)

func newConfigTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	s := New(Options{Core: mock.New(), Title: "test", Logger: discardLogger(), ConfigStore: configstore.NewMockStore()})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s.Start(ctx)
	t.Cleanup(s.Close)
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return s, srv
}

func postJSON(t *testing.T, url string, payload any) (int, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(payload)
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return resp.StatusCode, out
}

func editContent(t *testing.T, base string) string {
	t.Helper()
	resp, err := http.Get(base + "/api/v1/config/edit")
	if err != nil {
		t.Fatalf("GET edit: %v", err)
	}
	defer resp.Body.Close()
	var snap struct {
		Content string `json:"content"`
		Path    string `json:"path"`
		SHA256  string `json:"sha256"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
		t.Fatalf("解析 edit: %v", err)
	}
	if snap.Content == "" || snap.Path == "" || len(snap.SHA256) != 64 {
		t.Fatalf("edit 响应不完整: %+v", snap)
	}
	return snap.Content
}

func TestConfigEditEndpoint(t *testing.T) {
	_, srv := newConfigTestServer(t)
	if content := editContent(t, srv.URL); !strings.Contains(content, "mixed-port") {
		t.Fatalf("edit 内容不含 mixed-port")
	}
}

func TestConfigValidateEndpoint(t *testing.T) {
	_, srv := newConfigTestServer(t)
	content := editContent(t, srv.URL)
	status, out := postJSON(t, srv.URL+"/api/v1/config/validate", map[string]string{"content": content})
	if status != http.StatusOK || out["valid"] != true {
		t.Fatalf("validate = %d %+v", status, out)
	}
	status, out = postJSON(t, srv.URL+"/api/v1/config/validate", map[string]string{"content": "proxies: []\n"})
	if status != http.StatusBadRequest || out["invalid"] != true {
		t.Fatalf("非法 validate = %d %+v", status, out)
	}
}

func TestConfigDiffEndpoint(t *testing.T) {
	_, srv := newConfigTestServer(t)
	content := editContent(t, srv.URL)
	changed := strings.Replace(content, "log-level: info", "log-level: warning", 1)
	status, out := postJSON(t, srv.URL+"/api/v1/config/diff", map[string]string{"content": changed})
	if status != http.StatusOK {
		t.Fatalf("diff = %d %+v", status, out)
	}
	diff, ok := out["diff"].(map[string]any)
	if !ok {
		t.Fatalf("diff 字段缺失: %+v", out)
	}
	if diff["added"].(float64) != 1 || diff["removed"].(float64) != 1 {
		t.Fatalf("diff 计数 = %+v", diff)
	}
	if !strings.Contains(diff["unified"].(string), "-log-level: info") {
		t.Fatalf("unified 缺少删除行: %+v", diff)
	}
}

func TestConfigApplyEndpoint(t *testing.T) {
	_, srv := newConfigTestServer(t)
	content := editContent(t, srv.URL)
	changed := strings.Replace(content, "log-level: info", "log-level: warning", 1)
	status, out := postJSON(t, srv.URL+"/api/v1/config/apply", map[string]string{"content": changed})
	if status != http.StatusOK || out["applied"] != true {
		t.Fatalf("apply = %d %+v", status, out)
	}
	// 再读 edit 应返回新内容。
	if got := editContent(t, srv.URL); !strings.Contains(got, "log-level: warning") {
		t.Fatalf("apply 后 live 未更新")
	}
	// 审计应至少一条。
	resp, err := http.Get(srv.URL + "/api/v1/config/history")
	if err != nil {
		t.Fatalf("GET history: %v", err)
	}
	defer resp.Body.Close()
	var hist struct {
		History []configstore.AuditEntry `json:"history"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&hist); err != nil {
		t.Fatalf("解析 history: %v", err)
	}
	if len(hist.History) == 0 || hist.History[len(hist.History)-1].Result != "applied" {
		t.Fatalf("history = %+v", hist.History)
	}
}

func TestConfigApplyInvalidEndpoint(t *testing.T) {
	_, srv := newConfigTestServer(t)
	status, out := postJSON(t, srv.URL+"/api/v1/config/apply", map[string]string{"content": "proxies: []\n"})
	if status != http.StatusBadRequest || out["invalid"] != true {
		t.Fatalf("apply 非法配置 = %d %+v", status, out)
	}
}

func TestConfigEndpointsUnavailableWithoutStore(t *testing.T) {
	s := New(Options{Core: mock.New(), Title: "test", Logger: discardLogger()})
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/config/edit")
	if err != nil {
		t.Fatalf("GET edit: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501", resp.StatusCode)
	}
}

func TestConfigApplyProgressEndpoint(t *testing.T) {
	_, srv := newConfigTestServer(t)

	// 初始状态：idle 且 finished。
	resp, err := http.Get(srv.URL + "/api/v1/config/apply/progress")
	if err != nil {
		t.Fatalf("GET progress: %v", err)
	}
	var initial map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&initial)
	resp.Body.Close()
	if initial["stage"] != "idle" || initial["finished"] != true {
		t.Fatalf("initial progress = %+v", initial)
	}

	// 应用后：done 且 finished。
	content := "mixed-port: 17890\nmode: rule\nproxies:\n  - name: n1\n    type: direct\nproxy-groups:\n  - name: PROXY\n    type: select\n    proxies: [n1]\nrules:\n  - MATCH,PROXY\n"
	status, _ := postJSON(t, srv.URL+"/api/v1/config/apply", map[string]any{"content": content})
	if status != http.StatusOK {
		t.Fatalf("apply status = %d, want 200", status)
	}
	resp, err = http.Get(srv.URL + "/api/v1/config/apply/progress")
	if err != nil {
		t.Fatalf("GET progress after apply: %v", err)
	}
	var after map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&after)
	resp.Body.Close()
	if after["stage"] != "done" || after["finished"] != true {
		t.Fatalf("after progress = %+v", after)
	}
}
