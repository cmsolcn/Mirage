package validate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrEnv 表示校验环境不可用（mihomo 二进制找不到/不可执行），CLI 映射退出码 71。
var ErrEnv = errors.New("校验环境不可用")

// 默认内核校验超时（design §9.2）。
const defaultKernelTimeout = 10 * time.Second

// maxStderr 是错误信息中保留的 stderr 上限（design §9.2：前后各 2 KiB）。
const maxStderr = 4 << 10

// Runner 抽象外部命令执行，便于测试注入（生产实现为 ExecRunner）。
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr []byte, err error)
}

// ExecRunner 用 os/exec 执行命令（参数数组、无 shell）。
type ExecRunner struct{}

// Run 执行命令并返回 stdout/stderr；非零退出码通过 error 返回。
func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// ResolveBinary 按 design §9.2 的优先级解析 mihomo 二进制：
// 显式路径（含目录分隔符时必须绝对且存在）或 PATH 查找。
func ResolveBinary(binary string) (string, error) {
	if binary == "" {
		binary = "mihomo"
	}
	if strings.ContainsRune(binary, filepath.Separator) {
		if !filepath.IsAbs(binary) {
			return "", fmt.Errorf("%w: mihomo 二进制必须是绝对路径或 PATH 中的命令名（当前 %q）", ErrEnv, binary)
		}
		info, err := os.Stat(binary)
		if err != nil {
			return "", fmt.Errorf("%w: 找不到 mihomo 二进制 %s: %v", ErrEnv, binary, err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("%w: mihomo 二进制 %s 是目录", ErrEnv, binary)
		}
		return binary, nil
	}
	path, err := exec.LookPath(binary)
	if err != nil {
		return "", fmt.Errorf("%w: PATH 中找不到 %q（可用 --mihomo 指定）", ErrEnv, binary)
	}
	return path, nil
}

// KernelOptions 控制 mihomo -t 调用。
type KernelOptions struct {
	// Runner 为 nil 时使用 ExecRunner。
	Runner Runner
	// Binary 是 --mihomo 或 sources.mihomo.binary；空表示 PATH 中的 mihomo。
	Binary string
	// Config 是待校验的候选配置路径。
	Config string
	// WorkDir 是 mihomo -d 工作目录；空表示不传 -d。
	WorkDir string
	// Timeout 为 0 时使用 10s。
	Timeout time.Duration
}

// Kernel 执行 `mihomo [-d <workdir>] -t -f <config>`（design §9.2）。
// 退出码非 0 或超时返回 ErrInvalid（78）；二进制不可用返回 ErrEnv（71）。
func Kernel(ctx context.Context, opts KernelOptions) error {
	binary, err := ResolveBinary(opts.Binary)
	if err != nil {
		return err
	}
	runner := opts.Runner
	if runner == nil {
		runner = ExecRunner{}
	}

	args := make([]string, 0, 5)
	if opts.WorkDir != "" {
		args = append(args, "-d", opts.WorkDir)
	}
	args = append(args, "-t", "-f", opts.Config)

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultKernelTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	_, stderr, err := runner.Run(runCtx, binary, args...)
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: mihomo -t 超时（%s）", ErrInvalid, timeout)
	}
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("%w: 无法执行 mihomo: %v", ErrEnv, err)
	}
	return fmt.Errorf("%w: mihomo -t 失败: %v；stderr: %s", ErrInvalid, err, truncateStderr(stderr))
}

// truncateStderr 截断 stderr（前后各 2 KiB），避免错误信息过长（design §9.2）。
func truncateStderr(stderr []byte) string {
	s := strings.TrimSpace(string(stderr))
	if len(s) <= maxStderr {
		return s
	}
	const half = maxStderr / 2
	removed := len(s) - 2*half
	return s[:half] + "…(截断 " + strconv.Itoa(removed) + " 字节)…" + s[len(s)-half:]
}
