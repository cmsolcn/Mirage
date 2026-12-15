package syncview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// lockedBuffer 是可并发写入的日志缓冲，用于断言调度器日志（不泄漏命令输出）。
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func captureLogger() (*slog.Logger, *lockedBuffer) {
	buf := &lockedBuffer{}
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})), buf
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func readRuns(t *testing.T, counter string) int {
	t.Helper()
	data, err := os.ReadFile(counter)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("读取计数文件: %v", err)
	}
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line != "" {
			n++
		}
	}
	return n
}

func waitFor(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("等待超时（%v）：%s", timeout, desc)
}

func waitDone(t *testing.T, done <-chan struct{}, timeout time.Duration) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(timeout):
		t.Fatalf("调度器未在 %v 内退出", timeout)
	}
}

// TestSchedulerTriggersAfterIntervalStopsAndRedacts 验证：首次在 interval 后触发、按间隔重复、
// 不更新 last_run、日志不泄漏同步输出、ctx 取消后停止且不再触发。
func TestSchedulerTriggersAfterIntervalStopsAndRedacts(t *testing.T) {
	dir := t.TempDir()
	counter := filepath.Join(dir, "runs.log")
	const secret = "SENSITIVE-TOKEN-ABC"
	script := writeScript(t, fmt.Sprintf("echo run >> %s\necho \"sync ok token=%s\"\nexit 0", shellQuote(counter), secret))
	logger, logs := captureLogger()
	v := New(dir, []string{script}, 5*time.Second, logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const interval = 150 * time.Millisecond
	done := v.StartScheduler(ctx, interval)

	// 首次触发应在 interval 之后，而不是启动时立刻执行。
	time.Sleep(interval / 4)
	if n := readRuns(t, counter); n != 0 {
		t.Fatalf("调度器不应在首个 interval 前触发，runs=%d", n)
	}
	waitFor(t, 3*time.Second, "调度器首次触发", func() bool { return readRuns(t, counter) >= 1 })
	waitFor(t, 3*time.Second, "调度器重复触发", func() bool { return readRuns(t, counter) >= 2 })

	// last_run 仍是“手动触发”的投影：定时同步不应写入。
	if rep := v.Status(); rep.LastRun != nil {
		t.Fatalf("定时同步不应更新 last_run: %+v", rep.LastRun)
	}
	if strings.Contains(logs.String(), secret) {
		t.Fatalf("定时同步日志泄漏了命令输出: %q", logs.String())
	}
	if !strings.Contains(logs.String(), "定时同步完成") {
		t.Fatalf("日志应包含定时同步完成记录: %q", logs.String())
	}

	cancel()
	waitDone(t, done, 2*time.Second)
	before := readRuns(t, counter)
	time.Sleep(2 * interval)
	if after := readRuns(t, counter); after != before {
		t.Fatalf("ctx 取消后调度器仍在触发: before=%d after=%d", before, after)
	}
	if rep := v.Status(); rep.Running {
		t.Fatalf("停止后 running 应为 false: %+v", rep)
	}
}

// TestSchedulerSkipsWhileManualRunning 验证手动同步进行中时调度器跳过（ErrBusy），不重叠执行。
func TestSchedulerSkipsWhileManualRunning(t *testing.T) {
	dir := t.TempDir()
	counter := filepath.Join(dir, "runs.log")
	script := writeScript(t, fmt.Sprintf("echo run >> %s\nsleep 1\nexit 0", shellQuote(counter)))
	logger, logs := captureLogger()
	v := New(dir, []string{script}, 5*time.Second, logger)

	manualDone := make(chan error, 1)
	go func() {
		_, err := v.Run(context.Background())
		manualDone <- err
	}()
	waitFor(t, 2*time.Second, "手动同步进入 running", func() bool { return v.Status().Running })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := v.StartScheduler(ctx, 40*time.Millisecond)
	waitFor(t, 2*time.Second, "调度器记录跳过日志", func() bool { return strings.Contains(logs.String(), "定时同步跳过") })

	if n := readRuns(t, counter); n != 1 {
		t.Fatalf("手动同步进行中时调度器不应启动第二次同步，runs=%d", n)
	}
	cancel()
	waitDone(t, done, 2*time.Second)
	if err := <-manualDone; err != nil {
		t.Fatalf("手动同步失败: %v", err)
	}
	if n := readRuns(t, counter); n != 1 {
		t.Fatalf("跳过后总执行次数应为 1，得到 %d", n)
	}
}

// TestManualRunBusyWhileScheduled 验证定时同步进行中时手动触发返回 ErrBusy（互斥双向生效）。
func TestManualRunBusyWhileScheduled(t *testing.T) {
	dir := t.TempDir()
	counter := filepath.Join(dir, "runs.log")
	script := writeScript(t, fmt.Sprintf("echo run >> %s\nsleep 0.8\nexit 0", shellQuote(counter)))
	v := New(dir, []string{script}, 5*time.Second, discardLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := v.StartScheduler(ctx, 30*time.Millisecond)
	waitFor(t, 2*time.Second, "定时同步进入 running", func() bool { return v.Status().Running && readRuns(t, counter) >= 1 })

	if _, err := v.Run(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("定时同步进行中手动触发 err = %v，期望 ErrBusy", err)
	}
	cancel()
	waitDone(t, done, 2*time.Second)
	waitFor(t, 2*time.Second, "running 复位", func() bool { return !v.Status().Running })
	if n := readRuns(t, counter); n != 1 {
		t.Fatalf("定时同步与手动触发不应重叠执行，runs=%d", n)
	}
}

// TestSchedulerStopsInFlightOnCancel 验证 ctx 取消会终止正在执行的同步并退出调度循环。
func TestSchedulerStopsInFlightOnCancel(t *testing.T) {
	dir := t.TempDir()
	counter := filepath.Join(dir, "runs.log")
	script := writeScript(t, fmt.Sprintf("echo run >> %s\nexec sleep 5", shellQuote(counter)))
	v := New(dir, []string{script}, 10*time.Second, discardLogger())

	ctx, cancel := context.WithCancel(context.Background())
	done := v.StartScheduler(ctx, 30*time.Millisecond)
	waitFor(t, 2*time.Second, "定时同步进入 running", func() bool { return v.Status().Running })

	start := time.Now()
	cancel()
	waitDone(t, done, 2*time.Second)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("ctx 取消后停止过慢: %v", elapsed)
	}
	waitFor(t, 2*time.Second, "running 复位", func() bool { return !v.Status().Running })
}

// TestSchedulerDisabled 验证 interval<=0 或未配置 run_command 时不启动调度器。
func TestSchedulerDisabled(t *testing.T) {
	counter := filepath.Join(t.TempDir(), "runs.log")
	script := writeScript(t, fmt.Sprintf("echo run >> %s", shellQuote(counter)))

	// interval=0：立即返回已关闭 channel，不执行命令。
	v := New(t.TempDir(), []string{script}, time.Second, discardLogger())
	select {
	case <-v.StartScheduler(context.Background(), 0):
	default:
		t.Fatal("interval=0 时应返回已关闭的 done channel")
	}
	// 未配置 run_command：即使 interval>0 也不启动。
	v2 := New(t.TempDir(), nil, time.Second, discardLogger())
	select {
	case <-v2.StartScheduler(context.Background(), 30*time.Millisecond):
	default:
		t.Fatal("未配置 run_command 时应返回已关闭的 done channel")
	}
	time.Sleep(100 * time.Millisecond)
	if n := readRuns(t, counter); n != 0 {
		t.Fatalf("未启动时不应执行同步，runs=%d", n)
	}
}
