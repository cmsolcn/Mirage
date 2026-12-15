package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestUIRedirect 验证 /ui 与 /ui/ 由 server 层 302 到 /（替代原 nginx redirect），
// 且不影响 SPA 回退与 API。
func TestUIRedirect(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, path := range []string{"/ui", "/ui/"} {
		req, err := http.NewRequest(http.MethodGet, ts.URL+path, nil)
		if err != nil {
			t.Fatalf("NewRequest %s: %v", path, err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusFound {
			t.Errorf("GET %s status = %d，期望 302", path, resp.StatusCode)
		}
		if loc := resp.Header.Get("Location"); loc != "/" {
			t.Errorf("GET %s Location = %q，期望 /", path, loc)
		}
	}

	// 根路径仍由内嵌前端/占位页正常响应。
	resp, err := client.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET / status = %d，期望 200", resp.StatusCode)
	}

	// 其它 /ui/... 不应被误重定向（走 SPA 回退）。
	resp, err = client.Get(ts.URL + "/ui/legacy")
	if err != nil {
		t.Fatalf("GET /ui/legacy: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /ui/legacy status = %d，期望 200（SPA 回退）", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "" {
		t.Errorf("GET /ui/legacy 不应重定向，Location=%q", loc)
	}

	// API 不受影响。
	code, body := getJSON(t, ts.URL+"/api/v1/panel")
	if code != http.StatusOK || body["version"] == nil {
		t.Errorf("API 受影响: code=%d body=%v", code, body)
	}
}

// TestUIRedirectNoRedirectForUISubpath 验证仅 /ui、/ui/ 精确匹配重定向；
// 非 GET 方法不命中重定向路由（仍走原有 mux 行为）。
func TestUIRedirectOnlyExactGET(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/ui", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("POST /ui: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusFound {
		t.Errorf("POST /ui 不应 302，实际 %d", resp.StatusCode)
	}
}
