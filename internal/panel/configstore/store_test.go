package configstore

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/deploy"
	"github.com/cmsolcn/mirage/internal/validate"
)

// fakeRunner 是注入的 mihomo -t 执行器。
type fakeRunner struct {
	mu    sync.Mutex
	err   error
	calls int
	args  []string
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.args = append([]string(nil), args...)
	return []byte("ok"), []byte("stderr detail"), f.err
}

// fakeController 是假 mihomo controller。
type fakeController struct {
	mu             sync.Mutex
	reloadFailures int
	versionFailure int
	reloads        int
	versions       int
}

func (c *fakeController) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /configs", func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.reloads++
		if c.reloads <= c.reloadFailures {
			http.Error(w, `{"message":"rejected by kernel"}`, http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /version", func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.versions++
		if c.versions <= c.versionFailure {
			http.Error(w, `{"message":"probe failed"}`, http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, `{"meta":true,"version":"v1.19.34-test"}`)
	})
	return mux
}

func (c *fakeController) counts() (reloads, versions int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reloads, c.versions
}

const (
	configA = `mixed-port: 17890
mode: rule
log-level: info
proxies:
  - {name: node-a, type: socks5, server: 127.0.0.1, port: 1080}
proxy-groups:
  - {name: PROXY, type: select, proxies: [node-a, DIRECT]}
rules:
  - MATCH,PROXY
`
	configB = `mixed-port: 17890
mode: rule
log-level: warning
proxies:
  - {name: node-a, type: socks5, server: 127.0.0.1, port: 1080}
proxy-groups:
  - {name: PROXY, type: select, proxies: [node-a, DIRECT]}
rules:
  - MATCH,PROXY
`
)

type storeTestEnv struct {
	store  *FileStore
	runner *fakeRunner
	ctl    *fakeController
	live   string
	dir    string
}

func newStoreTestEnv(t *testing.T, opts ...func(*FileStore)) *storeTestEnv {
	t.Helper()
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(live, []byte(configA), 0o640); err != nil {
		t.Fatalf("写 live: %v", err)
	}
	stub := filepath.Join(dir, "mihomo-stub")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("写 stub: %v", err)
	}
	ctl := &fakeController{}
	srv := httptest.NewServer(ctl.handler())
	t.Cleanup(srv.Close)

	runner := &fakeRunner{}
	store := &FileStore{
		LivePath:        live,
		Binary:          stub,
		WorkDir:         dir,
		HistoryDir:      filepath.Join(dir, "history"),
		ValidateTimeout: 2 * time.Second,
		Runner:          runner,
		Controller:      deploy.NewController(srv.URL, "test-secret", nil, 2*time.Second),
	}
	for _, opt := range opts {
		opt(store)
	}
	return &storeTestEnv{store: store, runner: runner, ctl: ctl, live: live, dir: dir}
}

func (e *storeTestEnv) readLive(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(e.live)
	if err != nil {
		t.Fatalf("读 live: %v", err)
	}
	return string(data)
}

func (e *storeTestEnv) mustReadAudit(t *testing.T) []AuditEntry {
	t.Helper()
	entries, err := ReadAudit(filepath.Join(e.dir, "history", "audit.jsonl"), 10)
	if err != nil {
		t.Fatalf("读审计: %v", err)
	}
	return entries
}

func TestApplyValidConfig(t *testing.T) {
	env := newStoreTestEnv(t)
	res, err := env.store.Apply(context.Background(), []byte(configB), "test")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !res.Applied || res.RolledBack {
		t.Fatalf("Applied/RolledBack = %v/%v", res.Applied, res.RolledBack)
	}
	if got := env.readLive(t); got != configB {
		t.Fatalf("live 未更新")
	}
	if env.runner.calls != 1 {
		t.Fatalf("mihomo -t 调用次数 = %d, want 1", env.runner.calls)
	}
	if reloads, versions := env.ctl.counts(); reloads != 1 || versions != 1 {
		t.Fatalf("reload/version = %d/%d, want 1/1", reloads, versions)
	}
	info, err := os.Stat(env.live)
	if err != nil {
		t.Fatalf("stat live: %v", err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("live 权限 = %o, want 640", info.Mode().Perm())
	}
	entries := env.mustReadAudit(t)
	if len(entries) != 1 || entries[0].Result != "applied" {
		t.Fatalf("审计 = %+v", entries)
	}
	matches, _ := filepath.Glob(filepath.Join(env.dir, "history", "backup-*.yaml"))
	if len(matches) != 1 {
		t.Fatalf("备份文件数 = %d, want 1", len(matches))
	}
}

func TestApplyNoOp(t *testing.T) {
	env := newStoreTestEnv(t)
	if _, err := env.store.Apply(context.Background(), []byte(configB), "test"); err != nil {
		t.Fatalf("首次 Apply: %v", err)
	}
	res, err := env.store.Apply(context.Background(), []byte(configB), "test")
	if err != nil {
		t.Fatalf("二次 Apply: %v", err)
	}
	if res.Applied {
		t.Fatalf("no-op 不应 applied")
	}
	if reloads, _ := env.ctl.counts(); reloads != 1 {
		t.Fatalf("no-op 不应重载，reloads=%d", reloads)
	}
	entries := env.mustReadAudit(t)
	if len(entries) != 2 || entries[1].Result != "no-op" {
		t.Fatalf("审计 = %+v", entries)
	}
}

func TestApplyInvalidL1KeepsLive(t *testing.T) {
	env := newStoreTestEnv(t)
	res, err := env.store.Apply(context.Background(), []byte("proxies: []\n"), "test")
	if err == nil || !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
	if res.Applied {
		t.Fatalf("非法配置不应 applied")
	}
	if got := env.readLive(t); got != configA {
		t.Fatalf("live 被改动")
	}
	if reloads, _ := env.ctl.counts(); reloads != 0 {
		t.Fatalf("非法配置不应重载，reloads=%d", reloads)
	}
	entries := env.mustReadAudit(t)
	if len(entries) != 1 || entries[0].Result != "invalid" {
		t.Fatalf("审计 = %+v", entries)
	}
}

func TestApplyKernelFailureKeepsLive(t *testing.T) {
	env := newStoreTestEnv(t, func(s *FileStore) {
		s.Runner = &fakeRunner{err: errors.New("test failed: bad config")}
	})
	_, err := env.store.Apply(context.Background(), []byte(configB), "test")
	if err == nil || !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
	if !strings.Contains(err.Error(), "test failed: bad config") {
		t.Fatalf("错误未包含内核 stderr: %v", err)
	}
	if got := env.readLive(t); got != configA {
		t.Fatalf("live 被改动")
	}
}

func TestApplyReloadFailureRollsBack(t *testing.T) {
	env := newStoreTestEnv(t)
	env.ctl.reloadFailures = 1 // 首次重载失败，回滚时重载成功
	res, err := env.store.Apply(context.Background(), []byte(configB), "test")
	if err == nil || !errors.Is(err, ErrRolledBack) {
		t.Fatalf("err = %v, want ErrRolledBack", err)
	}
	if !res.RolledBack || !res.Applied {
		t.Fatalf("Applied/RolledBack = %v/%v, want true/true", res.Applied, res.RolledBack)
	}
	if got := env.readLive(t); got != configA {
		t.Fatalf("live 未回滚")
	}
	entries := env.mustReadAudit(t)
	if len(entries) != 1 || entries[0].Result != "rolled-back" {
		t.Fatalf("审计 = %+v", entries)
	}
}

func TestApplyProbeFailureRollsBack(t *testing.T) {
	env := newStoreTestEnv(t)
	env.ctl.versionFailure = 1
	_, err := env.store.Apply(context.Background(), []byte(configB), "test")
	if err == nil || !errors.Is(err, ErrRolledBack) {
		t.Fatalf("err = %v, want ErrRolledBack", err)
	}
	if got := env.readLive(t); got != configA {
		t.Fatalf("live 未回滚")
	}
}

func TestApplyRollbackFailure(t *testing.T) {
	env := newStoreTestEnv(t)
	env.ctl.reloadFailures = 100 // 重载与回滚重载全部失败
	res, err := env.store.Apply(context.Background(), []byte(configB), "test")
	if err == nil || !errors.Is(err, ErrRollbackFailed) {
		t.Fatalf("err = %v, want ErrRollbackFailed", err)
	}
	if !res.Applied || res.RolledBack {
		t.Fatalf("Applied/RolledBack = %v/%v, want true/false", res.Applied, res.RolledBack)
	}
	// deploy.Rollback 会先把备份写回 live，再重载；重载失败时 live 已是备份内容，
	// 但内核仍运行新配置——此时必须人工介入（错误信息会说明）。
	if got := env.readLive(t); got != configA {
		t.Fatalf("回滚失败时 live 应为备份内容（人工介入）")
	}
	entries := env.mustReadAudit(t)
	if len(entries) != 1 || entries[0].Result != "rollback-failed" {
		t.Fatalf("审计 = %+v", entries)
	}
}

func TestApplyWithoutController(t *testing.T) {
	env := newStoreTestEnv(t, func(s *FileStore) { s.Controller = nil })
	res, err := env.store.Apply(context.Background(), []byte(configB), "test")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !res.Applied || res.RolledBack {
		t.Fatalf("Applied/RolledBack = %v/%v", res.Applied, res.RolledBack)
	}
	if got := env.readLive(t); got != configB {
		t.Fatalf("live 未更新")
	}
}

func TestHistoryAndDiff(t *testing.T) {
	env := newStoreTestEnv(t)
	if _, err := env.store.Apply(context.Background(), []byte(configB), "test"); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	history, err := env.store.History(context.Background(), 5)
	if err != nil || len(history) != 1 {
		t.Fatalf("History = %v, %v", history, err)
	}
	diff, err := env.store.Diff(context.Background(), []byte(configB))
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if diff.Added != 0 || diff.Removed != 0 {
		t.Fatalf("diff = %+v, want 空", diff)
	}
}

func TestMockStore(t *testing.T) {
	store := NewMockStore()
	snap, err := store.Read(context.Background())
	if err != nil || snap.Content == "" {
		t.Fatalf("Read = %+v, %v", snap, err)
	}
	if err := store.Validate(context.Background(), []byte("proxies: []\n")); err == nil {
		t.Fatalf("非法配置应报错")
	}
	res, err := store.Apply(context.Background(), []byte(configB), "test")
	if err != nil || !res.Applied {
		t.Fatalf("Apply = %+v, %v", res, err)
	}
	res, err = store.Apply(context.Background(), []byte(configB), "test")
	if err != nil || res.Applied {
		t.Fatalf("二次 Apply 应为 no-op: %+v, %v", res, err)
	}
	history, err := store.History(context.Background(), 10)
	if err != nil || len(history) != 2 {
		t.Fatalf("History = %+v, %v", history, err)
	}
}

func TestApplyKernelArgs(t *testing.T) {
	env := newStoreTestEnv(t)
	if _, err := env.store.Apply(context.Background(), []byte(configB), "test"); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	args := env.runner.args
	if len(args) != 5 || args[0] != "-d" || args[1] != env.dir || args[2] != "-t" || args[3] != "-f" || !strings.Contains(args[4], ".config.yaml.tmp-") {
		t.Fatalf("mihomo -t 参数 = %v", args)
	}
}

// 确保 FileStore 满足 Store 接口。
var _ Store = (*FileStore)(nil)
var _ Store = (*MockStore)(nil)

// 防止未使用导入（validate.Runner 用于类型断言）。
var _ validate.Runner = (*fakeRunner)(nil)

func TestFileStoreApplyStages(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	valid := "mode: rule\nmixed-port: 17890\nproxies:\n  - name: n1\n    type: direct\nproxy-groups:\n  - name: PROXY\n    type: select\n    proxies: [n1]\nrules:\n  - MATCH,PROXY\n"
	if err := os.WriteFile(live, []byte(valid), 0o640); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "mihomo")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := &FileStore{
		LivePath:        live,
		Binary:          bin,
		HistoryDir:      filepath.Join(dir, "history"),
		ValidateTimeout: time.Second,
		Runner:          &fakeRunner{},
	}
	var stages []string
	store.SetOnStage(func(stage string) { stages = append(stages, stage) })
	updated := strings.Replace(valid, "17890", "17891", 1)
	if _, err := store.Apply(context.Background(), []byte(updated), "tester"); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := []string{"validating", "writing"}
	if len(stages) != len(want) {
		t.Fatalf("stages = %v, want %v", stages, want)
	}
	for i := range want {
		if stages[i] != want[i] {
			t.Fatalf("stages = %v, want %v", stages, want)
		}
	}
}
