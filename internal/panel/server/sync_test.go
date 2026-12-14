package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/mock"
	"github.com/cmsolcn/mirage/internal/panel/syncview"
	"github.com/cmsolcn/mirage/internal/state"
)

func newSyncTestServer(t *testing.T, view *syncview.View) *Server {
	t.Helper()
	s := New(Options{
		Core:   mock.New(),
		Title:  "test",
		Logger: discardLogger(),
		Panel:  PanelInfo{Version: "0.3.0-dev", Commit: "abc1234", StartedAt: time.Now(), AuthEnabled: true},
		Sync:   view,
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s.Start(ctx)
	t.Cleanup(s.Close)
	return s
}

func writeSyncState(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	st := &state.State{
		Schema: 1, LastAttemptAt: "2026-12-14T22:00:00+08:00", LastSuccessAt: "2026-12-14T22:00:01+08:00",
		LastResult: state.ResultOK, LastConfigSHA256: "deadbeef", LastGoodSHA256: "deadbeef",
		Source:     state.SourceInfo{HTTPStatus: 200, ProfileUpdateIntervalHours: 12, ProxyCount: 3},
		Controller: state.ControllerInfo{Address: "http://127.0.0.1:9091", Version: "v1.19.34"},
		Mihomo:     state.MihomoInfo{Binary: "/usr/local/bin/mihomo", ValidateOK: true},
	}
	if err := st.Save(dir); err != nil {
		t.Fatalf("save state: %v", err)
	}
}

func writeSyncScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-sync.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	return path
}

func TestHealthz(t *testing.T) {
	s := newSyncTestServer(t, nil)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d", resp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["status"] != "ok" || body["version"] != "0.3.0-dev" || body["commit"] != "abc1234" {
		t.Errorf("healthz body = %v", body)
	}
	if _, ok := body["time"]; !ok {
		t.Errorf("healthz 缺 time: %v", body)
	}
}

func TestSyncStatusWithoutView(t *testing.T) {
	s := newSyncTestServer(t, nil)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	code, body := getJSON(t, ts.URL+"/api/v1/sync")
	if code != http.StatusOK || body["available"] != false {
		t.Fatalf("sync status: code=%d body=%v", code, body)
	}
	// 未启用时手动触发返回 501。
	resp, err := http.Post(ts.URL+"/api/v1/sync/run", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("run 未启用 status = %d，期望 501", resp.StatusCode)
	}
}

func TestSyncStatusReportsState(t *testing.T) {
	stateDir := t.TempDir()
	writeSyncState(t, stateDir)
	view := syncview.New(stateDir, []string{"/bin/true"}, 10*time.Second, discardLogger())
	s := newSyncTestServer(t, view)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	code, body := getJSON(t, ts.URL+"/api/v1/sync")
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if body["available"] != true || body["can_run"] != true || body["state_dir"] != stateDir {
		t.Errorf("sync report = %v", body)
	}
	st, _ := body["state"].(map[string]any)
	if st == nil {
		t.Fatalf("缺少 state: %v", body)
	}
	if st["last_result"] != "ok" || st["proxy_count"].(float64) != 3 || st["controller_version"] != "v1.19.34" {
		t.Errorf("state 快照不符: %v", st)
	}
	if _, leaked := st["subscription_userinfo_raw"]; leaked {
		t.Errorf("不应返回原始用量串: %v", st)
	}
}

func TestSyncRunExecutesConfiguredCommand(t *testing.T) {
	stateDir := t.TempDir()
	writeSyncState(t, stateDir)
	script := writeSyncScript(t, `echo "sync ok: 3 proxies, sha=deadbeef, no-op"`)
	view := syncview.New(stateDir, []string{script}, 5*time.Second, discardLogger())
	s := newSyncTestServer(t, view)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/v1/sync/run", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("run status = %d body=%s", resp.StatusCode, data)
	}
	var out struct {
		Result struct {
			ExitCode int    `json:"exit_code"`
			Output   string `json:"output"`
		} `json:"result"`
		Status json.RawMessage `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Result.ExitCode != 0 || !strings.Contains(out.Result.Output, "no-op") {
		t.Errorf("result = %+v", out.Result)
	}
	if len(out.Status) == 0 {
		t.Error("响应应包含 status")
	}
}

func TestSyncRunSemanticExitCode(t *testing.T) {
	script := writeSyncScript(t, `echo "候选配置被校验拒绝" >&2; exit 75`)
	view := syncview.New(t.TempDir(), []string{script}, 5*time.Second, discardLogger())
	s := newSyncTestServer(t, view)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/v1/sync/run", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("非零退出码应返回 200（语义退出码），实际 %d", resp.StatusCode)
	}
	var out struct {
		Result struct {
			ExitCode int `json:"exit_code"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Result.ExitCode != 75 {
		t.Errorf("exit_code = %d，期望 75", out.Result.ExitCode)
	}
}
