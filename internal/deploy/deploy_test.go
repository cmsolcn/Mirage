package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/fsutil"
)

// controllerStub 是 controller 的 httptest 假实现。
type controllerStub struct {
	mu            sync.Mutex
	reloads       []string
	reloadStatus  int
	reloadBody    string
	versionStatus int
	versionBody   string
	lastAuth      string
}

func newControllerServer(t *testing.T, stub *controllerStub) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/configs", func(w http.ResponseWriter, r *http.Request) {
		stub.mu.Lock()
		stub.lastAuth = r.Header.Get("Authorization")
		var body struct {
			Path string `json:"path"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.Method == http.MethodPut {
			stub.reloads = append(stub.reloads, body.Path)
		}
		status := stub.reloadStatus
		respBody := stub.reloadBody
		stub.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(respBody))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		stub.mu.Lock()
		stub.lastAuth = r.Header.Get("Authorization")
		status := stub.versionStatus
		body := stub.versionBody
		stub.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func (s *controllerStub) reloadCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.reloads)
}

func TestNewController(t *testing.T) {
	c := NewController("127.0.0.1:9090", "secret", nil, 0)
	if c.BaseURL != "http://127.0.0.1:9090" {
		t.Errorf("BaseURL = %q，期望补 http://", c.BaseURL)
	}
	if c.Timeout != 10*time.Second {
		t.Errorf("Timeout = %s，期望默认 10s", c.Timeout)
	}
	if c.Client == nil {
		t.Error("Client 不应为 nil")
	}
	c2 := NewController("https://panel.example.com", "", nil, 3*time.Second)
	if c2.BaseURL != "https://panel.example.com" {
		t.Errorf("BaseURL = %q，原有 scheme 应保留", c2.BaseURL)
	}
	if c2.Timeout != 3*time.Second {
		t.Errorf("Timeout = %s，期望 3s", c2.Timeout)
	}
}

func TestReloadSuccess(t *testing.T) {
	stub := &controllerStub{}
	srv := newControllerServer(t, stub)
	ctrl := NewController(strings.TrimPrefix(srv.URL, "http://"), "s3cret", nil, 2*time.Second)

	live := filepath.Join(t.TempDir(), "config.yaml")
	if err := ctrl.Reload(context.Background(), live); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if stub.reloadCount() != 1 {
		t.Fatalf("PUT /configs 调用 %d 次，期望 1", stub.reloadCount())
	}
	if stub.reloads[0] != live {
		t.Errorf("body.path = %q，期望 %q", stub.reloads[0], live)
	}
	if stub.lastAuth != "Bearer s3cret" {
		t.Errorf("Authorization = %q，期望 Bearer s3cret", stub.lastAuth)
	}
}

func TestReloadNon204(t *testing.T) {
	stub := &controllerStub{reloadStatus: http.StatusBadRequest, reloadBody: "bad config: missing dns"}
	srv := newControllerServer(t, stub)
	ctrl := NewController(strings.TrimPrefix(srv.URL, "http://"), "", nil, 2*time.Second)

	err := ctrl.Reload(context.Background(), "/tmp/config.yaml")
	if !errors.Is(err, ErrReload) {
		t.Fatalf("期望 ErrReload，得到 %v", err)
	}
	for _, want := range []string{"HTTP 400", "bad config"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误缺少 %q: %v", want, err)
		}
	}
}

func TestReloadUnauthorized(t *testing.T) {
	stub := &controllerStub{reloadStatus: http.StatusUnauthorized}
	srv := newControllerServer(t, stub)
	ctrl := NewController(strings.TrimPrefix(srv.URL, "http://"), "wrong", nil, 2*time.Second)

	if err := ctrl.Reload(context.Background(), "/tmp/config.yaml"); !errors.Is(err, ErrReload) {
		t.Fatalf("期望 ErrReload，得到 %v", err)
	}
}

func TestVersion(t *testing.T) {
	stub := &controllerStub{versionBody: `{"meta":true,"version":"v1.19.34"}`}
	srv := newControllerServer(t, stub)
	ctrl := NewController(strings.TrimPrefix(srv.URL, "http://"), "", nil, 2*time.Second)

	got, err := ctrl.Version(context.Background())
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if got != "v1.19.34" {
		t.Errorf("version = %q", got)
	}
}

func TestVersionErrors(t *testing.T) {
	cases := []struct {
		name string
		stub *controllerStub
		want string
	}{
		{"HTTP 失败", &controllerStub{versionStatus: http.StatusServiceUnavailable}, "HTTP 503"},
		{"坏 JSON", &controllerStub{versionBody: "{not json"}, "解析 /version"},
		{"缺少 version", &controllerStub{versionBody: `{"meta":true}`}, "缺少 version"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newControllerServer(t, tc.stub)
			ctrl := NewController(strings.TrimPrefix(srv.URL, "http://"), "", nil, 2*time.Second)
			_, err := ctrl.Version(context.Background())
			if !errors.Is(err, ErrProbe) {
				t.Fatalf("期望 ErrProbe，得到 %v", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("错误缺少 %q: %v", tc.want, err)
			}
		})
	}
}

func TestProbeConnectivity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	if err := ProbeConnectivity(context.Background(), srv.URL, srv.Client()); err != nil {
		t.Fatalf("ProbeConnectivity: %v", err)
	}
}

func TestProbeConnectivityFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)

	err := ProbeConnectivity(context.Background(), srv.URL, srv.Client())
	if !errors.Is(err, ErrProbe) {
		t.Fatalf("期望 ErrProbe，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "502") {
		t.Errorf("错误应包含状态码: %v", err)
	}
}

func TestProbeConnectivityNilClient(t *testing.T) {
	if err := ProbeConnectivity(context.Background(), "http://127.0.0.1/", nil); !errors.Is(err, ErrProbe) {
		t.Fatalf("期望 ErrProbe，得到 %v", err)
	}
}

func TestNewProxyClientUsesProxy(t *testing.T) {
	var gotHost string
	var mu sync.Mutex
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotHost = r.URL.Host
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(proxy.Close)

	client := NewProxyClient(strings.TrimPrefix(proxy.URL, "http://"), 2*time.Second)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://probe.example.com/generate_204", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("经代理请求: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("状态码 = %d，期望 204", resp.StatusCode)
	}
	mu.Lock()
	defer mu.Unlock()
	if gotHost != "probe.example.com" {
		t.Errorf("代理收到的 Host = %q，期望 probe.example.com", gotHost)
	}
}

func TestRollbackSuccess(t *testing.T) {
	stub := &controllerStub{}
	srv := newControllerServer(t, stub)
	ctrl := NewController(strings.TrimPrefix(srv.URL, "http://"), "", nil, 2*time.Second)

	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	lastGood := filepath.Join(dir, "last-good.yaml")
	if err := os.WriteFile(live, []byte("mixed-port: 7891\n"), 0o640); err != nil {
		t.Fatalf("写 live: %v", err)
	}
	good := []byte("mixed-port: 7890\n")
	if err := os.WriteFile(lastGood, good, 0o600); err != nil {
		t.Fatalf("写 last-good: %v", err)
	}

	if err := Rollback(context.Background(), ctrl, live, lastGood, fsutil.Options{Mode: 0o640}); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	got, err := os.ReadFile(live)
	if err != nil {
		t.Fatalf("读取 live: %v", err)
	}
	if !bytes.Equal(got, good) {
		t.Errorf("live = %q，期望 last-good 内容", got)
	}
	if stub.reloadCount() != 1 {
		t.Errorf("回滚后应重载 1 次，实际 %d", stub.reloadCount())
	}
}

func TestRollbackMissingLastGood(t *testing.T) {
	ctrl := NewController("127.0.0.1:1", "", nil, 2*time.Second)
	dir := t.TempDir()
	err := Rollback(context.Background(), ctrl, filepath.Join(dir, "config.yaml"), filepath.Join(dir, "last-good.yaml"), fsutil.Options{})
	if !errors.Is(err, ErrRollback) {
		t.Fatalf("期望 ErrRollback，得到 %v", err)
	}
}

func TestRollbackInvalidLastGood(t *testing.T) {
	ctrl := NewController("127.0.0.1:1", "", nil, 2*time.Second)
	dir := t.TempDir()
	lastGood := filepath.Join(dir, "last-good.yaml")
	if err := os.WriteFile(lastGood, []byte("a: [\n"), 0o600); err != nil {
		t.Fatalf("写 last-good: %v", err)
	}
	err := Rollback(context.Background(), ctrl, filepath.Join(dir, "config.yaml"), lastGood, fsutil.Options{})
	if !errors.Is(err, ErrRollback) {
		t.Fatalf("期望 ErrRollback，得到 %v", err)
	}
}

func TestRollbackReloadFails(t *testing.T) {
	stub := &controllerStub{reloadStatus: http.StatusBadRequest, reloadBody: "rejected"}
	srv := newControllerServer(t, stub)
	ctrl := NewController(strings.TrimPrefix(srv.URL, "http://"), "", nil, 2*time.Second)

	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	lastGood := filepath.Join(dir, "last-good.yaml")
	if err := os.WriteFile(live, []byte("mixed-port: 7891\n"), 0o640); err != nil {
		t.Fatalf("写 live: %v", err)
	}
	if err := os.WriteFile(lastGood, []byte("mixed-port: 7890\n"), 0o600); err != nil {
		t.Fatalf("写 last-good: %v", err)
	}

	err := Rollback(context.Background(), ctrl, live, lastGood, fsutil.Options{Mode: 0o640})
	if !errors.Is(err, ErrRollback) {
		t.Fatalf("期望 ErrRollback，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "回滚后重载失败") {
		t.Errorf("错误应说明回滚后重载失败: %v", err)
	}
}

func TestSummarize(t *testing.T) {
	got := summarize([]byte("line1\nline2\n"))
	if got != "line1 line2" {
		t.Errorf("summarize = %q", got)
	}
	if got := summarize(nil); got != "(空响应体)" {
		t.Errorf("空响应体 = %q", got)
	}
	long := strings.Repeat("a", 300)
	got = summarize([]byte(long))
	if len([]rune(got)) > 201 || !strings.HasSuffix(got, "…") {
		t.Errorf("长响应体未按 200 字截断: len=%d", len([]rune(got)))
	}
}
