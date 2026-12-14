package configstore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeXrayRunner struct {
	err    error
	stderr []byte
	calls  int
}

func (r *fakeXrayRunner) Run(_ context.Context, _ string, _ ...string) ([]byte, []byte, error) {
	r.calls++
	return nil, r.stderr, r.err
}

func newXrayFixture(t *testing.T) (dir, live, history, binary string) {
	t.Helper()
	dir = t.TempDir()
	live = filepath.Join(dir, "config.json")
	if err := os.WriteFile(live, []byte(`{"log":{"loglevel":"warning"}}`), 0o600); err != nil {
		t.Fatalf("写 live 配置: %v", err)
	}
	history = filepath.Join(dir, "history")
	binary = filepath.Join(dir, "xray")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("写 xray 脚本: %v", err)
	}
	return dir, live, history, binary
}

func newXrayStore(t *testing.T, runner *fakeXrayRunner, restartFunc func(context.Context) error, probe func(context.Context) error) (*XrayStore, string, string) {
	t.Helper()
	_, live, history, binary := newXrayFixture(t)
	return NewXrayStore(XrayStoreOptions{
		LivePath:        live,
		Binary:          binary,
		HistoryDir:      history,
		ValidateTimeout: 2 * time.Second,
		Runner:          runner,
		Restart:         restartFunc,
		Probe:           probe,
	}), live, history
}

func TestXrayApplyNoop(t *testing.T) {
	runner := &fakeXrayRunner{}
	store, live, _ := newXrayStore(t, runner, nil, nil)
	content, err := os.ReadFile(live)
	if err != nil {
		t.Fatalf("读 live: %v", err)
	}
	res, err := store.Apply(context.Background(), content, "tester")
	if err != nil {
		t.Fatalf("Apply(no-op): %v", err)
	}
	if res.Applied || res.RolledBack {
		t.Fatalf("no-op 结果异常: %+v", res)
	}
	if runner.calls != 0 {
		t.Fatalf("no-op 不应执行校验，calls=%d", runner.calls)
	}
}

func TestXrayApplySuccess(t *testing.T) {
	runner := &fakeXrayRunner{}
	restarts, probes := 0, 0
	store, live, history := newXrayStore(t,
		runner,
		func(context.Context) error { restarts++; return nil },
		func(context.Context) error { probes++; return nil })
	newConfig := []byte(`{"log":{"loglevel":"debug"}}`)
	res, err := store.Apply(context.Background(), newConfig, "tester")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !res.Applied || res.RolledBack {
		t.Fatalf("Apply 结果异常: %+v", res)
	}
	if runner.calls != 1 || restarts != 1 || probes != 1 {
		t.Fatalf("调用次数异常: runner=%d restart=%d probe=%d", runner.calls, restarts, probes)
	}
	got, err := os.ReadFile(live)
	if err != nil {
		t.Fatalf("读 live: %v", err)
	}
	if string(got) != string(newConfig) {
		t.Fatalf("live 未更新: %s", got)
	}
	info, err := os.Stat(live)
	if err != nil {
		t.Fatalf("stat live: %v", err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("live 权限 = %o，期望 640", info.Mode().Perm())
	}
	if matches, _ := filepath.Glob(filepath.Join(history, "backup-*.json")); len(matches) != 1 {
		t.Fatalf("备份数量 = %d，期望 1", len(matches))
	}
	audit, err := ReadAudit(filepath.Join(history, "audit.jsonl"), 10)
	if err != nil {
		t.Fatalf("读审计: %v", err)
	}
	if len(audit) != 1 || audit[0].Result != "applied" {
		t.Fatalf("审计内容异常: %+v", audit)
	}
}

func TestXrayApplyInvalidKeepsLive(t *testing.T) {
	runner := &fakeXrayRunner{err: errors.New("exit status 23"), stderr: []byte("Configuration failed")}
	restarts := 0
	store, live, _ := newXrayStore(t, runner, func(context.Context) error { restarts++; return nil }, nil)
	before, _ := os.ReadFile(live)
	_, err := store.Apply(context.Background(), []byte(`{"bad":`), "tester")
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("期望 ErrInvalid，得到 %v", err)
	}
	after, _ := os.ReadFile(live)
	if string(before) != string(after) {
		t.Fatalf("校验失败却改动了 live")
	}
	if restarts != 0 {
		t.Fatalf("校验失败不应重启（%d）", restarts)
	}
}

func TestXrayApplyRestartFailureRollsBack(t *testing.T) {
	runner := &fakeXrayRunner{}
	before, _ := os.ReadFile(filepath.Join("", ""))
	_ = before
	store, live, history := newXrayStore(t, runner, nil, nil)
	orig, _ := os.ReadFile(live)
	restarts := 0
	store.opts.Restart = func(context.Context) error {
		restarts++
		if restarts == 1 {
			return errors.New("systemctl exit 1")
		}
		return nil
	}
	_, err := store.Apply(context.Background(), []byte(`{"log":{"loglevel":"debug"}}`), "tester")
	if !errors.Is(err, ErrRolledBack) {
		t.Fatalf("期望 ErrRolledBack，得到 %v", err)
	}
	got, _ := os.ReadFile(live)
	if string(got) != string(orig) {
		t.Fatalf("回滚后 live 内容不符")
	}
	audit, _ := ReadAudit(filepath.Join(history, "audit.jsonl"), 10)
	if len(audit) != 1 || audit[0].Result != "rolled-back" {
		t.Fatalf("审计内容异常: %+v", audit)
	}
	if restarts != 2 {
		t.Fatalf("重启次数 = %d，期望 2（首次失败+回滚重启）", restarts)
	}
}

func TestXrayApplyProbeFailureRollsBack(t *testing.T) {
	runner := &fakeXrayRunner{}
	store, live, _ := newXrayStore(t, runner, func(context.Context) error { return nil }, nil)
	orig, _ := os.ReadFile(live)
	probes := 0
	store.opts.Probe = func(context.Context) error {
		probes++
		if probes == 1 {
			return errors.New("gRPC unavailable")
		}
		return nil
	}
	_, err := store.Apply(context.Background(), []byte(`{"log":{"loglevel":"debug"}}`), "tester")
	if !errors.Is(err, ErrRolledBack) {
		t.Fatalf("期望 ErrRolledBack，得到 %v", err)
	}
	got, _ := os.ReadFile(live)
	if string(got) != string(orig) {
		t.Fatalf("回滚后 live 内容不符")
	}
}

func TestXrayApplyRollbackFailed(t *testing.T) {
	runner := &fakeXrayRunner{}
	store, _, _ := newXrayStore(t, runner, func(context.Context) error { return errors.New("restart failed") }, nil)
	_, err := store.Apply(context.Background(), []byte(`{"log":{"loglevel":"debug"}}`), "tester")
	if !errors.Is(err, ErrRollbackFailed) {
		t.Fatalf("期望 ErrRollbackFailed，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "人工") {
		t.Fatalf("错误信息应提示人工介入: %v", err)
	}
}

func TestXrayApplyMissingLive(t *testing.T) {
	store, live, _ := newXrayStore(t, &fakeXrayRunner{}, nil, nil)
	if err := os.Remove(live); err != nil {
		t.Fatalf("删除 live: %v", err)
	}
	_, err := store.Apply(context.Background(), []byte(`{}`), "tester")
	if !errors.Is(err, ErrApply) {
		t.Fatalf("期望 ErrApply，得到 %v", err)
	}
}
