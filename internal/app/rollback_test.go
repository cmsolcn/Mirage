package app

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/deploy"
	"github.com/cmsolcn/mirage/internal/state"
)

// reloadController 返回假 controller：GET /version 固定成功；PUT /configs 按 reloadStatus 响应。
func reloadController(t *testing.T, reloadStatus int) (*httptest.Server, *int) {
	t.Helper()
	reloads := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"meta":true,"version":"v1.19.34-test"}`))
		case r.URL.Path == "/configs" && r.Method == http.MethodPut:
			if reloadStatus != http.StatusNoContent {
				w.WriteHeader(reloadStatus)
				return
			}
			reloads++
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &reloads
}

func TestRollbackRestoresLastGood(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	stateDir := filepath.Join(dir, "state")
	srv, reloads := reloadController(t, http.StatusNoContent)
	addr := strings.TrimPrefix(srv.URL, "http://")
	lastGood := "external-controller: " + addr + "\nsecret: \"s3cret\"\nproxies:\n  - {name: old, type: socks5, server: 127.0.0.1, port: 1080}\n"
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("mkdir state: %v", err)
	}
	if err := os.WriteFile(state.LastGoodPath(stateDir), []byte(lastGood), 0o600); err != nil {
		t.Fatalf("写入 last-good: %v", err)
	}
	if err := os.WriteFile(live, []byte("proxies: []\n"), 0o600); err != nil {
		t.Fatalf("写入 live: %v", err)
	}
	writeSourcesFile(t, dir, live, stateDir)

	rep, err := Rollback(context.Background(), loadSet(t, dir))
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rep.ControllerAddress != addr {
		t.Errorf("ControllerAddress = %q，期望 %q", rep.ControllerAddress, addr)
	}
	if *reloads != 1 {
		t.Errorf("reload 次数 = %d，期望 1", *reloads)
	}
	got, err := os.ReadFile(live)
	if err != nil {
		t.Fatalf("读取 live: %v", err)
	}
	if !bytes.Equal(got, []byte(lastGood)) {
		t.Errorf("live 未被 last-good 替换")
	}
	st, err := state.Load(stateDir)
	if err != nil {
		t.Fatalf("state.Load: %v", err)
	}
	if st.LastResult != state.ResultRolledBack {
		t.Errorf("last_result = %q，期望 %q", st.LastResult, state.ResultRolledBack)
	}
	if st.LastConfigSHA256 != shaHex([]byte(lastGood)) {
		t.Errorf("last_config_sha256 未更新")
	}
}

func TestRollbackMissingLastGood(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	writeSourcesFile(t, dir, live, filepath.Join(dir, "state"))

	if _, err := Rollback(context.Background(), loadSet(t, dir)); !errors.Is(err, ErrNotExist) {
		t.Fatalf("期望 ErrNotExist，得到 %v", err)
	}
}

func TestRollbackLastGoodWithoutController(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	stateDir := filepath.Join(dir, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(state.LastGoodPath(stateDir), []byte("proxies: []\n"), 0o600); err != nil {
		t.Fatalf("写入 last-good: %v", err)
	}
	writeSourcesFile(t, dir, live, stateDir)

	if _, err := Rollback(context.Background(), loadSet(t, dir)); !errors.Is(err, ErrConfig) {
		t.Fatalf("期望 ErrConfig，得到 %v", err)
	}
}

func TestRollbackReloadFailure(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	stateDir := filepath.Join(dir, "state")
	srv, _ := reloadController(t, http.StatusInternalServerError)
	addr := strings.TrimPrefix(srv.URL, "http://")
	lastGood := "external-controller: " + addr + "\nsecret: \"s3cret\"\nproxies: []\n"
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(state.LastGoodPath(stateDir), []byte(lastGood), 0o600); err != nil {
		t.Fatalf("写入 last-good: %v", err)
	}
	writeSourcesFile(t, dir, live, stateDir)

	if _, err := Rollback(context.Background(), loadSet(t, dir)); !errors.Is(err, deploy.ErrRollback) {
		t.Fatalf("期望 deploy.ErrRollback，得到 %v", err)
	}
}
