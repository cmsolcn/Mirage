package validate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stubRunner 是 Runner 的测试实现，记录调用参数并返回预设结果。
type stubRunner struct {
	stdout, stderr []byte
	err            error
	name           string
	args           []string
	block          bool // 为 true 时等待 ctx 结束并返回 ctx.Err()
}

func (s *stubRunner) Run(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	s.name = name
	s.args = append([]string(nil), args...)
	if s.block {
		<-ctx.Done()
		return nil, nil, ctx.Err()
	}
	return s.stdout, s.stderr, s.err
}

// fakeBinary 在临时目录写入一个可解析（不执行）的 mihomo 二进制路径。
func fakeBinary(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mihomo")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("写入假二进制: %v", err)
	}
	return path
}

func TestKernelPassesArgs(t *testing.T) {
	runner := &stubRunner{}
	workDir := t.TempDir()
	config := filepath.Join(t.TempDir(), "config.yaml")

	err := Kernel(context.Background(), KernelOptions{
		Runner:  runner,
		Binary:  fakeBinary(t),
		Config:  config,
		WorkDir: workDir,
		Timeout: time.Second,
	})
	if err != nil {
		t.Fatalf("期望成功，得到错误: %v", err)
	}
	want := []string{"-d", workDir, "-t", "-f", config}
	if len(runner.args) != len(want) {
		t.Fatalf("args = %v，期望 %v", runner.args, want)
	}
	for i := range want {
		if runner.args[i] != want[i] {
			t.Errorf("args[%d] = %q，期望 %q", i, runner.args[i], want[i])
		}
	}
	if !filepath.IsAbs(runner.name) {
		t.Errorf("binary = %q，期望绝对路径", runner.name)
	}
}

func TestKernelWithoutWorkDir(t *testing.T) {
	runner := &stubRunner{}
	config := filepath.Join(t.TempDir(), "config.yaml")
	if err := Kernel(context.Background(), KernelOptions{Runner: runner, Binary: fakeBinary(t), Config: config}); err != nil {
		t.Fatalf("Kernel: %v", err)
	}
	want := []string{"-t", "-f", config}
	if strings.Join(runner.args, " ") != strings.Join(want, " ") {
		t.Errorf("args = %v，期望 %v", runner.args, want)
	}
}

func TestKernelFailure(t *testing.T) {
	runner := &stubRunner{
		err:    errors.New("exit status 1"),
		stderr: []byte("test failed: bad reality field"),
	}
	err := Kernel(context.Background(), KernelOptions{Runner: runner, Binary: fakeBinary(t), Config: "c.yaml"})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("期望 ErrInvalid，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "test failed: bad reality field") {
		t.Errorf("错误应包含 stderr 摘要，得到 %v", err)
	}
}

func TestKernelTimeout(t *testing.T) {
	runner := &stubRunner{block: true}
	err := Kernel(context.Background(), KernelOptions{
		Runner:  runner,
		Binary:  fakeBinary(t),
		Config:  "c.yaml",
		Timeout: 30 * time.Millisecond,
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("期望 ErrInvalid，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "超时") {
		t.Errorf("错误应说明超时，得到 %v", err)
	}
}

func TestKernelStderrTruncated(t *testing.T) {
	long := strings.Repeat("A", 3000) + strings.Repeat("B", 3000) + "TAIL"
	runner := &stubRunner{err: errors.New("exit status 1"), stderr: []byte(long)}
	err := Kernel(context.Background(), KernelOptions{Runner: runner, Binary: fakeBinary(t), Config: "c.yaml"})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("期望 ErrInvalid，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "截断") {
		t.Errorf("超长 stderr 应被截断，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "TAIL") {
		t.Errorf("截断后应保留尾部内容，得到 %v", err)
	}
}

func TestResolveBinary(t *testing.T) {
	t.Run("absolute", func(t *testing.T) {
		path := fakeBinary(t)
		got, err := ResolveBinary(path)
		if err != nil || got != path {
			t.Fatalf("ResolveBinary(%q) = %q, %v", path, got, err)
		}
	})
	t.Run("missing-absolute", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing-mihomo")
		if _, err := ResolveBinary(path); !errors.Is(err, ErrEnv) {
			t.Fatalf("期望 ErrEnv，得到 %v", err)
		}
	})
	t.Run("directory", func(t *testing.T) {
		if _, err := ResolveBinary(t.TempDir()); !errors.Is(err, ErrEnv) {
			t.Fatalf("期望 ErrEnv，得到 %v", err)
		}
	})
	t.Run("relative-with-slash", func(t *testing.T) {
		if _, err := ResolveBinary("./mihomo"); !errors.Is(err, ErrEnv) {
			t.Fatalf("期望 ErrEnv，得到 %v", err)
		}
	})
	t.Run("path-lookup", func(t *testing.T) {
		got, err := ResolveBinary("sh")
		if err != nil {
			t.Fatalf("ResolveBinary(sh): %v", err)
		}
		if !filepath.IsAbs(got) {
			t.Errorf("PATH 查找结果 = %q，期望绝对路径", got)
		}
	})
	t.Run("path-missing", func(t *testing.T) {
		if _, err := ResolveBinary("mirage-no-such-binary"); !errors.Is(err, ErrEnv) {
			t.Fatalf("期望 ErrEnv，得到 %v", err)
		}
	})
}

func TestExecRunner(t *testing.T) {
	stdout, stderr, err := ExecRunner{}.Run(context.Background(), "sh", "-c", "echo out; echo err >&2; exit 0")
	if err != nil {
		t.Fatalf("ExecRunner: %v", err)
	}
	if strings.TrimSpace(string(stdout)) != "out" {
		t.Errorf("stdout = %q，期望 out", stdout)
	}
	if strings.TrimSpace(string(stderr)) != "err" {
		t.Errorf("stderr = %q，期望 err", stderr)
	}

	if _, _, err := (ExecRunner{}).Run(context.Background(), "sh", "-c", "exit 3"); err == nil {
		t.Fatal("非零退出码应返回错误")
	}
}
