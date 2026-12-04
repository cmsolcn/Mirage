package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/config"
	"github.com/cmsolcn/mirage/internal/state"
)

// writeSourcesFile 在 dir 下写一份最小 sources.yaml，并返回其路径。
func writeSourcesFile(t *testing.T, dir, livePath, stateDir string) string {
	t.Helper()
	content := fmt.Sprintf(`version: 1
source:
  type: subscription
  url: "https://panel.example.com:2096/mihomo/FAKE"
  timeout: 2s
  retries: 0
mihomo:
  binary: "mihomo"
  config_path: %q
validate:
  timeout: 3s
state:
  dir: %q
`, livePath, stateDir)
	path := filepath.Join(dir, "sources.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入 sources.yaml: %v", err)
	}
	return path
}

// loadSet 通过 config.LoadAll 构造测试用 config.Set。
func loadSet(t *testing.T, dir string) *config.Set {
	t.Helper()
	set, warns, err := config.LoadAll(dir)
	if err != nil {
		t.Fatalf("config.LoadAll: %v", err)
	}
	if len(warns) != 0 {
		t.Fatalf("unexpected warnings: %v", warns)
	}
	return set
}

// versionServer 返回一个只响应 GET /version 的假 controller。
func versionServer(t *testing.T, version string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/version" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"meta":true,"version":%q}`, version)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// liveConfigWithController 写出一个含 controller 地址的 live 配置。
func liveConfigWithController(t *testing.T, path, address, secret string) {
	t.Helper()
	content := fmt.Sprintf("external-controller: %q\nsecret: %q\nproxies: []\n", address, secret)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入 live 配置: %v", err)
	}
}

func TestStatusWithControllerOnline(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	stateDir := filepath.Join(dir, "state")
	srv := versionServer(t, "v1.19.34-test")
	liveConfigWithController(t, live, strings.TrimPrefix(srv.URL, "http://"), "s3cret")
	writeSourcesFile(t, dir, live, stateDir)

	st := &state.State{
		Schema:           state.Schema,
		LastAttemptAt:    "2026-12-04T10:00:00Z",
		LastSuccessAt:    "2026-12-04T10:00:00Z",
		LastResult:       state.ResultOK,
		LastConfigSHA256: "abcdef0123456789",
		Source:           state.SourceInfo{ProxyCount: 1, SubscriptionUserinfoRaw: "upload=1024; download=2048; total=1073741824; expire=0"},
	}
	if err := st.Save(stateDir); err != nil {
		t.Fatalf("state.Save: %v", err)
	}

	rep, err := Status(context.Background(), loadSet(t, dir))
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !rep.ControllerOnline {
		t.Fatalf("ControllerOnline = false，ProbeError=%q", rep.ProbeError)
	}
	if rep.ControllerVersion != "v1.19.34-test" {
		t.Errorf("ControllerVersion = %q", rep.ControllerVersion)
	}
	if rep.State.LastResult != state.ResultOK || rep.State.Source.ProxyCount != 1 {
		t.Errorf("State 未正确加载: %+v", rep.State)
	}
}

func TestStatusWithoutLiveConfig(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "missing.yaml")
	stateDir := filepath.Join(dir, "state")
	writeSourcesFile(t, dir, live, stateDir)

	rep, err := Status(context.Background(), loadSet(t, dir))
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if rep.ControllerAddress != "" || rep.ControllerOnline {
		t.Errorf("live 不存在时不应探测 controller: %+v", rep)
	}
	if rep.State.LastAttemptAt != "" {
		t.Errorf("无 state 时应为空状态: %+v", rep.State)
	}
}

func TestStatusControllerOffline(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	stateDir := filepath.Join(dir, "state")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	liveConfigWithController(t, live, strings.TrimPrefix(srv.URL, "http://"), "s3cret")
	writeSourcesFile(t, dir, live, stateDir)

	rep, err := Status(context.Background(), loadSet(t, dir))
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if rep.ControllerAddress == "" {
		t.Fatal("应识别出 controller 地址")
	}
	if rep.ControllerOnline {
		t.Error("controller 返回 502 时不应视为在线")
	}
	if rep.ProbeError == "" {
		t.Error("ProbeError 不应为空")
	}
}

func TestStatusCorruptState(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	stateDir := filepath.Join(dir, "state")
	writeSourcesFile(t, dir, live, stateDir)
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(state.StatePath(stateDir), []byte("{not-json"), 0o600); err != nil {
		t.Fatalf("写入坏 state: %v", err)
	}
	if _, err := Status(context.Background(), loadSet(t, dir)); err == nil {
		t.Fatal("坏 state.json 期望报错，得到 nil")
	}
}
