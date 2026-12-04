package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/config"
	"github.com/cmsolcn/mirage/internal/fetch"
	"github.com/cmsolcn/mirage/internal/merge"
	"github.com/cmsolcn/mirage/internal/model"
	"github.com/cmsolcn/mirage/internal/patch"
	"github.com/cmsolcn/mirage/internal/state"
	"github.com/cmsolcn/mirage/internal/validate"
)

const testSecret = "test-secret"

// fixtureBody 读取合成订阅 fixture。
func fixtureBody(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("../testdata/subscription.sample.yaml")
	if err != nil {
		t.Fatalf("读取 fixture: %v", err)
	}
	return body
}

// stubKernel 是 validate.Runner 的测试实现，记录调用参数并返回预设结果。
type stubKernel struct {
	stdout, stderr []byte
	err            error
	calls          int
	name           string
	args           []string
}

func (s *stubKernel) Run(_ context.Context, name string, args ...string) ([]byte, []byte, error) {
	s.calls++
	s.name = name
	s.args = append([]string(nil), args...)
	return s.stdout, s.stderr, s.err
}

// fakeController 是 mihomo external-controller 的 httptest 假实现。
type fakeController struct {
	t             *testing.T
	srv           *httptest.Server
	mu            sync.Mutex
	reloads       []string
	failReloads   int
	versionStatus int
	version       string
}

func newFakeController(t *testing.T) *fakeController {
	t.Helper()
	fc := &fakeController{t: t, version: "v1.19.34-test"}
	mux := http.NewServeMux()
	mux.HandleFunc("/configs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+testSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body struct {
			Path string `json:"path"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		fc.mu.Lock()
		fc.reloads = append(fc.reloads, body.Path)
		if fc.failReloads > 0 {
			fc.failReloads--
			fc.mu.Unlock()
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fc.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fc.mu.Lock()
		status, version := fc.versionStatus, fc.version
		fc.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"meta":true,"version":%q}`, version)
	})
	fc.srv = httptest.NewServer(mux)
	t.Cleanup(fc.srv.Close)
	return fc
}

func (fc *fakeController) addr() string {
	return strings.TrimPrefix(fc.srv.URL, "http://")
}

// failNextReloads 让接下来 n 次 PUT /configs 返回 400（模拟内核拒绝配置）。
func (fc *fakeController) failNextReloads(n int) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	fc.failReloads = n
}

func (fc *fakeController) setVersionStatus(status int) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	fc.versionStatus = status
}

func (fc *fakeController) reloadCount() int {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return len(fc.reloads)
}

// testEnv 构造一套指向假面板/假 controller 的最小运行环境。
type testEnv struct {
	set      *config.Set
	live     string
	stateDir string
	stub     *stubKernel
	ctl      *fakeController
}

func testEnvFor(t *testing.T, url string) testEnv {
	t.Helper()
	dir := t.TempDir()
	live := filepath.Join(dir, "config.yaml")
	stateDir := filepath.Join(dir, "state")
	bin := filepath.Join(dir, "mihomo-stub")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("写入 stub mihomo: %v", err)
	}
	ctl := newFakeController(t)
	set := &config.Set{Sources: &model.Sources{
		Source: model.Source{
			Type:      "subscription",
			URL:       url,
			Timeout:   model.Duration(2 * time.Second),
			Retries:   0,
			UserAgent: "mirage/test",
		},
		Mihomo:   model.Mihomo{Binary: bin, ConfigPath: live, Group: ""},
		Validate: model.Validate{Timeout: model.Duration(3 * time.Second)},
		Reload: model.Reload{
			Mode:    "controller",
			Timeout: model.Duration(2 * time.Second),
			Probe:   model.Probe{Controller: true},
		},
		State: model.State{Dir: stateDir},
	}}
	set.Overlay = &model.Overlay{Raw: map[string]any{
		"external-controller": ctl.addr(),
		"secret":              testSecret,
		"mixed-port":          17890,
	}}
	return testEnv{set: set, live: live, stateDir: stateDir, stub: &stubKernel{}, ctl: ctl}
}

// run 用 stub 内核执行 RunSync（opts.Kernel 已设置时保留调用方实现）。
func (e testEnv) run(t *testing.T, opts SyncOptions) (*SyncResult, error) {
	t.Helper()
	if opts.Kernel == nil {
		opts.Kernel = e.stub
	}
	return RunSync(context.Background(), e.set, nil, opts)
}

// overlay 返回可变 overlay（测试中需要替换字段时使用）。
func (e testEnv) overlay() map[string]any {
	return e.set.Overlay.Raw
}

// loadState 读取 state.json。
func (e testEnv) loadState(t *testing.T) *state.State {
	t.Helper()
	st, err := state.Load(e.stateDir)
	if err != nil {
		t.Fatalf("读取 state: %v", err)
	}
	return st
}

// newPanel 启动 httptest 假面板。
func newPanel(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

// yamlPanel 返回固定订阅内容（application/yaml）。
func yamlPanel(t *testing.T, body []byte) *httptest.Server {
	t.Helper()
	return newPanel(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(body)
	})
}

func TestRunSyncSuccessDryRun(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Header().Set("Profile-Update-Interval", "12")
		_, _ = w.Write(body)
	})
	env := testEnvFor(t, srv.URL)

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("期望成功，得到错误: %v", err)
	}
	if res.ProxyCount != 2 {
		t.Errorf("ProxyCount = %d，期望 2", res.ProxyCount)
	}
	if !res.Validated {
		t.Error("Validated = false，期望已通过 L1 + 内核校验")
	}
	if res.LiveWritten {
		t.Error("dry-run 不应写 live")
	}
	if len(res.Warnings) != 0 {
		t.Errorf("Warnings = %v，期望为空（fixture 已含分组/规则）", res.Warnings)
	}
	if env.stub.calls != 1 {
		t.Errorf("内核校验调用 %d 次，期望 1", env.stub.calls)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(res.Candidate, &doc); err != nil {
		t.Fatalf("候选配置不是合法 YAML: %v", err)
	}
	if proxies, ok := doc["proxies"].([]any); !ok || len(proxies) != 2 {
		t.Errorf("候选配置 proxies = %#v，期望 2 个节点", doc["proxies"])
	}
	if res.Metadata.ProfileUpdateIntervalHours != 12 {
		t.Errorf("interval = %d，期望 12", res.Metadata.ProfileUpdateIntervalHours)
	}
	if _, err := os.Stat(env.live); !os.IsNotExist(err) {
		t.Errorf("dry-run 后 live 不应存在，stat err = %v", err)
	}
}

func TestRunSyncKernelArgs(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	if _, err := env.run(t, SyncOptions{DryRun: true}); err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if env.stub.calls != 1 {
		t.Fatalf("内核校验调用 %d 次，期望 1", env.stub.calls)
	}
	wantDir := filepath.Dir(env.live)
	if len(env.stub.args) < 5 || env.stub.args[0] != "-d" || env.stub.args[1] != wantDir ||
		env.stub.args[2] != "-t" || env.stub.args[3] != "-f" {
		t.Fatalf("mihomo 参数 = %v，期望 [-d %s -t -f <tmp>]", env.stub.args, wantDir)
	}
	if base := filepath.Base(env.stub.args[4]); !strings.HasPrefix(base, ".config.yaml.tmp-") {
		t.Errorf("临时文件 = %q，期望 config.yaml 同目录的 .tmp-* 文件", env.stub.args[4])
	}
}

func TestRunSyncWritesLiveAndReloads(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	res, err := env.run(t, SyncOptions{})
	if err != nil {
		t.Fatalf("期望成功，得到错误: %v", err)
	}
	if !res.LiveWritten || !res.Reloaded {
		t.Errorf("LiveWritten=%v Reloaded=%v，期望均为 true", res.LiveWritten, res.Reloaded)
	}
	if res.PendingReload || res.NoOp {
		t.Errorf("PendingReload=%v NoOp=%v，期望均为 false", res.PendingReload, res.NoOp)
	}
	if env.ctl.reloadCount() != 1 {
		t.Errorf("热重载调用 %d 次，期望 1", env.ctl.reloadCount())
	}
	got, err := os.ReadFile(env.live)
	if err != nil {
		t.Fatalf("读取 live: %v", err)
	}
	if !bytes.Equal(got, res.Candidate) {
		t.Error("live 内容应与候选配置一致")
	}
	info, err := os.Stat(env.live)
	if err != nil {
		t.Fatalf("stat live: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o640 {
		t.Errorf("live 权限 = %04o，期望 0640", perm)
	}
	if _, err := os.Stat(state.LastGoodPath(env.stateDir)); err != nil {
		t.Errorf("正常 sync 后应写入 last-good: %v", err)
	}
	st := env.loadState(t)
	if st.LastResult != state.ResultOK || st.ReloadPending {
		t.Errorf("state = %+v，期望 last_result=ok 且 reload_pending=false", st)
	}
	entries, _ := os.ReadDir(filepath.Dir(env.live))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".config.yaml.tmp-") {
			t.Errorf("残留临时文件: %s", e.Name())
		}
	}
}

func TestRunSyncNoOp(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	if _, err := env.run(t, SyncOptions{}); err != nil {
		t.Fatalf("首次 sync: %v", err)
	}
	res, err := env.run(t, SyncOptions{})
	if err != nil {
		t.Fatalf("二次 sync: %v", err)
	}
	if !res.NoOp {
		t.Error("内容未变化时应为 no-op（design D10）")
	}
	if res.LiveWritten || res.Reloaded {
		t.Error("no-op 不应重写 live 或重载")
	}
	if res.ControllerVersion != "v1.19.34-test" {
		t.Errorf("no-op 摘要应携带 controller 版本，得到 %q", res.ControllerVersion)
	}
	if env.ctl.reloadCount() != 1 {
		t.Errorf("热重载调用 %d 次，期望仅首次 1 次", env.ctl.reloadCount())
	}
	if st := env.loadState(t); st.LastResult != state.ResultNoOp {
		t.Errorf("last_result = %q，期望 no-op", st.LastResult)
	}
}

func TestRunSyncForceReloads(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	if _, err := env.run(t, SyncOptions{}); err != nil {
		t.Fatalf("首次 sync: %v", err)
	}
	res, err := env.run(t, SyncOptions{Force: true})
	if err != nil {
		t.Fatalf("强制 sync: %v", err)
	}
	if res.NoOp {
		t.Error("--force 时不应 no-op")
	}
	if !res.Reloaded || env.ctl.reloadCount() != 2 {
		t.Errorf("Reloaded=%v reloadCount=%d，期望 true/2", res.Reloaded, env.ctl.reloadCount())
	}
}

func TestRunSyncReloadFailureRollsBack(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	first, err := env.run(t, SyncOptions{})
	if err != nil {
		t.Fatalf("首次 sync: %v", err)
	}
	// 改变候选内容，并让 controller 拒绝新配置。
	env.overlay()["mixed-port"] = 17891
	env.ctl.failNextReloads(1) // 新配置被拒一次；回滚后的重载应成功

	_, err = env.run(t, SyncOptions{})
	if !errors.Is(err, ErrRolledBack) {
		t.Fatalf("期望 ErrRolledBack，得到 %v", err)
	}
	got, err := os.ReadFile(env.live)
	if err != nil {
		t.Fatalf("读取 live: %v", err)
	}
	if !bytes.Equal(got, first.Candidate) {
		t.Error("回滚后 live 应恢复为 last-good（首次候选配置）")
	}
	if env.ctl.reloadCount() != 3 {
		t.Errorf("热重载调用 %d 次，期望 3（首次 + 失败 + 回滚后）", env.ctl.reloadCount())
	}
	if st := env.loadState(t); st.LastResult != state.ResultRolledBack {
		t.Errorf("last_result = %q，期望 rolled-back", st.LastResult)
	}
}

func TestRunSyncRollbackFailed(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	if _, err := env.run(t, SyncOptions{}); err != nil {
		t.Fatalf("首次 sync: %v", err)
	}
	env.overlay()["mixed-port"] = 17891
	env.ctl.failNextReloads(10) // 新配置与回滚后的重载都失败

	_, err := env.run(t, SyncOptions{})
	if !errors.Is(err, ErrRollbackFailed) {
		t.Fatalf("期望 ErrRollbackFailed，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "人工") {
		t.Errorf("错误应提示人工介入，得到 %v", err)
	}
	if st := env.loadState(t); st.LastResult != state.ResultError {
		t.Errorf("last_result = %q，期望 error", st.LastResult)
	}
}

func TestRunSyncProbeFailureRollsBack(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	first, err := env.run(t, SyncOptions{})
	if err != nil {
		t.Fatalf("首次 sync: %v", err)
	}
	env.overlay()["mixed-port"] = 17891
	env.ctl.setVersionStatus(http.StatusServiceUnavailable)

	_, err = env.run(t, SyncOptions{})
	if !errors.Is(err, ErrRolledBack) {
		t.Fatalf("期望 ErrRolledBack，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "探测失败") {
		t.Errorf("错误应说明探测失败，得到 %v", err)
	}
	got, _ := os.ReadFile(env.live)
	if !bytes.Equal(got, first.Candidate) {
		t.Error("探测失败后应回滚到 last-good")
	}
}

func TestRunSyncLocked(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	lock, err := state.Acquire(env.stateDir)
	if err != nil {
		t.Fatalf("获取锁: %v", err)
	}
	defer func() { _ = lock.Release() }()

	if _, err := env.run(t, SyncOptions{}); !errors.Is(err, ErrLocked) {
		t.Fatalf("期望 ErrLocked，得到 %v", err)
	}
}

func TestRunSyncNoReload(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	res, err := env.run(t, SyncOptions{NoReload: true})
	if err != nil {
		t.Fatalf("期望成功，得到错误: %v", err)
	}
	if !res.LiveWritten || !res.PendingReload || res.Reloaded {
		t.Errorf("LiveWritten=%v PendingReload=%v Reloaded=%v，期望 true/true/false", res.LiveWritten, res.PendingReload, res.Reloaded)
	}
	if env.ctl.reloadCount() != 0 {
		t.Errorf("--no-reload 不应热重载，实际调用 %d 次", env.ctl.reloadCount())
	}
	st := env.loadState(t)
	if !st.ReloadPending || st.LastResult != state.ResultNoReload {
		t.Errorf("state = %+v，期望 reload_pending=true 且 last_result=no-reload", st)
	}
	if _, err := os.Stat(state.LastGoodPath(env.stateDir)); err != nil {
		t.Errorf("首次 --no-reload 应播种 last-good: %v", err)
	}
}

func TestRunSyncNoReloadFailureKeepsLive(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	old := []byte("mixed-port: 1\n")
	if err := os.WriteFile(env.live, old, 0o640); err != nil {
		t.Fatalf("预写 live: %v", err)
	}
	env.stub.err = errors.New("exit status 1")
	env.stub.stderr = []byte("test failed: bad config")

	res, err := env.run(t, SyncOptions{NoReload: true})
	if err != nil {
		t.Fatalf("--no-reload 下 live 存在时失败应退出 0（返回 nil error），得到 %v", err)
	}
	if len(res.Warnings) == 0 {
		t.Error("期望至少一条失败警告")
	}
	if !res.KeptLive {
		t.Error("KeptLive 应为 true（失败但按 --no-reload 策略保留 live）")
	}
	got, _ := os.ReadFile(env.live)
	if !bytes.Equal(got, old) {
		t.Errorf("live 必须保持不变，得到 %q", got)
	}
}

func TestRunSyncNoReloadRequiresExistingLive(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	env.stub.err = errors.New("exit status 1")
	if _, err := env.run(t, SyncOptions{NoReload: true}); !errors.Is(err, validate.ErrInvalid) {
		t.Fatalf("live 不存在时 --no-reload 失败应按类型返回错误，得到 %v", err)
	}
}

func TestRunSyncMissingControllerConfig(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)
	delete(env.overlay(), "external-controller")

	if _, err := env.run(t, SyncOptions{}); !errors.Is(err, ErrConfig) {
		t.Fatalf("期望 ErrConfig，得到 %v", err)
	}
	if _, err := os.Stat(env.live); !os.IsNotExist(err) {
		t.Errorf("缺少 controller 时不应写 live，stat err = %v", err)
	}
}

func TestRunSyncKernelFailureKeepsLive(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	old := []byte("mixed-port: 1\n")
	if err := os.WriteFile(env.live, old, 0o640); err != nil {
		t.Fatalf("预写 live: %v", err)
	}
	env.stub.err = errors.New("exit status 1")
	env.stub.stderr = []byte("test failed: bad reality field")

	_, err := env.run(t, SyncOptions{})
	if !errors.Is(err, validate.ErrInvalid) {
		t.Fatalf("期望 validate.ErrInvalid，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "test failed") {
		t.Errorf("错误应包含 mihomo stderr 摘要，得到 %v", err)
	}
	got, _ := os.ReadFile(env.live)
	if !bytes.Equal(got, old) {
		t.Errorf("内核校验失败后 live 必须保持不变，得到 %q", got)
	}
	if env.ctl.reloadCount() != 0 {
		t.Errorf("内核校验失败不应触发重载，实际 %d 次", env.ctl.reloadCount())
	}
}

func TestRunSyncKernelTimeout(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)
	env.stub.err = context.DeadlineExceeded

	_, err := env.run(t, SyncOptions{DryRun: true})
	if !errors.Is(err, validate.ErrInvalid) {
		t.Fatalf("期望 validate.ErrInvalid，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "超时") {
		t.Errorf("错误应说明超时，得到 %v", err)
	}
}

func TestRunSyncMissingMihomoBinary(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)
	env.set.Sources.Mihomo.Binary = filepath.Join(t.TempDir(), "missing", "mihomo")

	_, err := env.run(t, SyncOptions{})
	if !errors.Is(err, ErrNotExist) {
		t.Fatalf("期望 ErrNotExist（71），得到 %v", err)
	}
}

func TestRunSyncDryRunDegradesWithoutBinary(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)
	env.set.Sources.Mihomo.Binary = filepath.Join(t.TempDir(), "missing", "mihomo")

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("dry-run 缺少二进制应降级而不是失败: %v", err)
	}
	if res.Validated {
		t.Error("没有内核校验时 Validated 应为 false")
	}
	if len(res.Warnings) == 0 {
		t.Error("降级时应给出警告")
	}
}

func TestRunSyncMergesOverlay(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)
	env.overlay()["mode"] = "rule"
	env.set.Overlay.PrependRules = []string{"DOMAIN-SUFFIX,api.example.com,PROXY"}

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("期望成功，得到错误: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(res.Candidate, &doc); err != nil {
		t.Fatalf("候选配置不是合法 YAML: %v", err)
	}
	if doc["mixed-port"] != 17890 {
		t.Errorf("mixed-port = %#v，期望 17890", doc["mixed-port"])
	}
	rules, _ := doc["rules"].([]any)
	if len(rules) == 0 || rules[0] != "DOMAIN-SUFFIX,api.example.com,PROXY" {
		t.Errorf("prepend-rules 未生效，rules = %#v", doc["rules"])
	}
}

func TestRunSyncSemanticError(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)
	env.set.Overlay = &model.Overlay{Raw: map[string]any{"rules": []any{"MATCH,MISSING"}}}

	if _, err := env.run(t, SyncOptions{DryRun: true}); !errors.Is(err, merge.ErrSemantic) {
		t.Fatalf("期望 merge.ErrSemantic，得到 %v", err)
	}
}

func TestRunSyncUpstreamEmptyProxies(t *testing.T) {
	srv := yamlPanel(t, []byte("proxy-groups: []\nrules: []\n"))
	env := testEnvFor(t, srv.URL)

	if _, err := env.run(t, SyncOptions{DryRun: true}); !errors.Is(err, ErrUpstream) {
		t.Fatalf("期望 ErrUpstream，得到 %v", err)
	}
}

func TestRunSyncUpstreamInvalidYAML(t *testing.T) {
	srv := yamlPanel(t, []byte("proxies: [\n  - {name: bad\n"))
	env := testEnvFor(t, srv.URL)

	if _, err := env.run(t, SyncOptions{DryRun: true}); !errors.Is(err, ErrUpstream) {
		t.Fatalf("期望 ErrUpstream，得到 %v", err)
	}
}

func TestRunSyncUpstreamHTTPError(t *testing.T) {
	srv := newPanel(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	env := testEnvFor(t, srv.URL)

	_, err := env.run(t, SyncOptions{DryRun: true})
	var fe *fetch.Error
	if !errors.As(err, &fe) || fe.Kind != fetch.Permanent {
		t.Fatalf("期望 Permanent 拉取错误，得到 %v", err)
	}
}

func TestWriteCandidate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "candidate.yaml")
	data := []byte("proxies: []\n")

	if err := WriteCandidate(path, data); err != nil {
		t.Fatalf("WriteCandidate: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取候选配置: %v", err)
	}
	if string(got) != string(data) {
		t.Errorf("候选配置内容不一致")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("候选配置权限 = %04o，期望 0600", perm)
	}
}

func TestWriteCandidateMissingDir(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "candidate.yaml")
	if err := WriteCandidate(path, []byte("x")); err == nil {
		t.Fatal("目录不存在时期望错误，得到 nil")
	}
}

// findProxy 在候选配置中查找 name 含 sub 的节点。
func findProxy(t *testing.T, doc map[string]any, sub string) map[string]any {
	t.Helper()
	proxies, _ := doc["proxies"].([]any)
	for _, item := range proxies {
		node, _ := item.(map[string]any)
		if name, _ := node["name"].(string); strings.Contains(name, sub) {
			return node
		}
	}
	t.Fatalf("候选配置中找不到 name 含 %q 的节点", sub)
	return nil
}

func TestRunSyncAppliesPatches(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)
	env.set.Patches = &model.Patches{Version: 1, Patches: []model.PatchRule{{
		Name:  "fill",
		Match: map[string]any{"name": "node-c3d4"},
		Set: map[string]any{
			"flow":                                "xtls-rprx-vision",
			"reality-opts.support-x25519mlkem768": true,
		},
	}}}

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("期望成功，得到错误: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(res.Candidate, &doc); err != nil {
		t.Fatalf("候选配置不是合法 YAML: %v", err)
	}
	node := findProxy(t, doc, "node-c3d4")
	if node["flow"] != "xtls-rprx-vision" {
		t.Errorf("flow = %#v，期望补丁补齐", node["flow"])
	}
	reality, ok := node["reality-opts"].(map[string]any)
	if !ok || reality["support-x25519mlkem768"] != true {
		t.Errorf("reality-opts 未按补丁创建: %#v", node["reality-opts"])
	}
}

func TestRunSyncPatchConflict(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)
	env.set.Patches = &model.Patches{Version: 1, Patches: []model.PatchRule{{
		Set: map[string]any{"type.nested": true}, // type 是字符串，不能作为中间层
	}}}

	if _, err := env.run(t, SyncOptions{DryRun: true}); !errors.Is(err, patch.ErrConflict) {
		t.Fatalf("期望 patch.ErrConflict，得到 %v", err)
	}
}

// updateGolden 控制 golden 文件重写（必须人工 review diff，AGENTS.md §4）。
var updateGolden = flag.Bool("update", false, "更新 golden 文件")

// TestPipelineGoldenM4 是 merge + patch + render 的集成 golden：
// 用合成订阅 fixture + testdata/m4 的 overlay/patches，候选配置必须与 golden 字节一致。
func TestPipelineGoldenM4(t *testing.T) {
	srv := yamlPanel(t, fixtureBody(t))
	env := testEnvFor(t, srv.URL)

	overlay, ow, err := config.LoadOverlay("testdata/m4/overlay.yaml")
	if err != nil {
		t.Fatalf("加载 overlay: %v", err)
	}
	patches, pw, err := config.LoadPatches("testdata/m4/patches.yaml")
	if err != nil {
		t.Fatalf("加载 patches: %v", err)
	}
	if len(ow) != 0 || len(pw) != 0 {
		t.Fatalf("golden 输入不应有警告: overlay=%v patches=%v", ow, pw)
	}
	env.set.Overlay = overlay
	env.set.Patches = patches

	res, err := env.run(t, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("Warnings = %v，期望为空（overlay 已提供分组与规则）", res.Warnings)
	}

	goldenPath := "testdata/m4/candidate.golden.yaml"
	if *updateGolden {
		if err := os.WriteFile(goldenPath, res.Candidate, 0o644); err != nil {
			t.Fatalf("写入 golden: %v", err)
		}
		return
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("读取 golden（可先运行 go test ./internal/app -run TestPipelineGoldenM4 -update 生成）: %v", err)
	}
	if !bytes.Equal(res.Candidate, want) {
		t.Errorf("候选配置与 golden 不一致\n--- got ---\n%s\n--- want ---\n%s", res.Candidate, want)
	}
}
