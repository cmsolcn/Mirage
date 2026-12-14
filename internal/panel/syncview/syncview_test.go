package syncview

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/state"
)

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func writeState(t *testing.T, dir string, st *state.State) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if st != nil {
		if err := st.Save(dir); err != nil {
			t.Fatalf("save state: %v", err)
		}
	}
}

func writeScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-sync.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	return path
}

func TestStatusUnavailableWhenNoState(t *testing.T) {
	v := New(t.TempDir(), nil, time.Second, discardLogger())
	rep := v.Status()
	if rep.Available {
		t.Fatalf("无 state.json 时不应 available: %+v", rep)
	}
	if rep.Error != "" {
		t.Errorf("无 state.json 不应报错: %q", rep.Error)
	}
	if rep.CanRun || rep.Running {
		t.Errorf("默认不应可运行/运行中: %+v", rep)
	}
}

func TestStatusReportsSnapshot(t *testing.T) {
	dir := t.TempDir()
	st := &state.State{
		Schema: 1, LastAttemptAt: "2026-12-14T22:00:00+08:00", LastSuccessAt: "2026-12-14T22:00:01+08:00",
		LastResult: state.ResultOK, LastConfigSHA256: "abc123", LastGoodSHA256: "abc123",
		Source:     state.SourceInfo{HTTPStatus: 200, ProfileUpdateIntervalHours: 12, ProxyCount: 3, SubscriptionUserinfoRaw: "secret-ish"},
		Controller: state.ControllerInfo{Address: "http://127.0.0.1:9091", Version: "v1.19.34"},
		Mihomo:     state.MihomoInfo{Binary: "/usr/local/bin/mihomo", ValidateOK: true},
	}
	writeState(t, dir, st)
	v := New(dir, []string{"/bin/true"}, time.Minute, discardLogger())
	rep := v.Status()
	if !rep.Available || rep.State == nil {
		t.Fatalf("应可用: %+v", rep)
	}
	if rep.State.LastResult != state.ResultOK || rep.State.ProxyCount != 3 || rep.State.ControllerVersion != "v1.19.34" || !rep.State.ValidateOK {
		t.Errorf("快照字段不符: %+v", rep.State)
	}
	if !rep.CanRun {
		t.Error("配置 run_command 后 CanRun 应为 true")
	}
}

func TestStatusCorruptState(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	rep := New(dir, nil, time.Second, discardLogger()).Status()
	if rep.Available || rep.Error == "" {
		t.Fatalf("坏 state.json 应 available=false 且有错误: %+v", rep)
	}
}

func TestRunNotConfigured(t *testing.T) {
	v := New(t.TempDir(), nil, time.Second, discardLogger())
	if _, err := v.Run(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("Run error = %v，期望 ErrNotConfigured", err)
	}
}

func TestRunSuccess(t *testing.T) {
	script := writeScript(t, `echo "sync ok: 3 proxies, sha=ab12cd, reloaded"`)
	v := New(t.TempDir(), []string{script}, 5*time.Second, discardLogger())
	res, err := v.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.ExitCode != 0 {
		t.Errorf("exit code = %d", res.ExitCode)
	}
	if !strings.Contains(res.Output, "sync ok") {
		t.Errorf("output = %q", res.Output)
	}
	rep := v.Status()
	if rep.LastRun == nil || rep.LastRun.ExitCode != 0 || rep.Running {
		t.Errorf("Status 应带 last_run 且非 running: %+v", rep)
	}
}

func TestRunNonZeroExitIsSemantic(t *testing.T) {
	script := writeScript(t, `echo "订阅源不可用" >&2; exit 69`)
	v := New(t.TempDir(), []string{script}, 5*time.Second, discardLogger())
	res, err := v.Run(context.Background())
	if err != nil {
		t.Fatalf("非零退出码不应返回 error: %v", err)
	}
	if res.ExitCode != 69 || !strings.Contains(res.Output, "订阅源不可用") {
		t.Errorf("result = %+v", res)
	}
}

func TestRunTimeout(t *testing.T) {
	script := writeScript(t, `exec sleep 5`)
	v := New(t.TempDir(), []string{script}, 150*time.Millisecond, discardLogger())
	res, err := v.Run(context.Background())
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v，期望 ErrTimeout", err)
	}
	if res == nil || res.ExitCode != -1 || res.Error == "" {
		t.Errorf("超时结果 = %+v", res)
	}
}

func TestRunBusy(t *testing.T) {
	script := writeScript(t, `exec sleep 1`)
	v := New(t.TempDir(), []string{script}, 5*time.Second, discardLogger())
	done := make(chan error, 1)
	go func() { _, err := v.Run(context.Background()); done <- err }()
	// 等待 running 置位。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if v.Status().Running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := v.Run(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("并发 Run error = %v，期望 ErrBusy", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("首个 Run 失败: %v", err)
	}
}

func TestRunOutputTruncated(t *testing.T) {
	script := writeScript(t, `yes line | head -c 20000; exit 0`)
	v := New(t.TempDir(), []string{script}, 5*time.Second, discardLogger())
	res, err := v.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Output) > maxOutputBytes+64 {
		t.Errorf("输出未截断: %d 字节", len(res.Output))
	}
	if !strings.Contains(res.Output, "输出已截断") {
		t.Errorf("输出应带截断提示: %q", res.Output[len(res.Output)-40:])
	}
}
