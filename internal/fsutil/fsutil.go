// Package fsutil 提供安全的原子文件替换工具（design §6.8、§7.1 步骤 7–9）。
//
// 用法：WriteTemp 在目标同目录创建 0600 临时文件并写入内容，校验通过后
// Commit 设置最终权限/属组并 rename 原子覆盖目标；任一步失败都不会改动目标。
package fsutil

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
)

// DefaultMode 是 live 配置文件的最终权限（design §6.1：0640）。
const DefaultMode os.FileMode = 0o640

// Options 控制最终文件的权限与属组。
type Options struct {
	// Mode 是最终权限；0 表示使用 DefaultMode。
	Mode os.FileMode
	// Group 是最终属组名；空表示不修改属组，不存在时返回警告而不失败。
	Group string
}

// WriteTemp 在 target 所在目录创建权限 0600 的临时文件，写入 data 并 fsync。
// 返回临时文件绝对路径；调用方负责在失败时删除，或调用 Commit 完成替换。
func WriteTemp(target string, data []byte) (string, error) {
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".tmp-*")
	if err != nil {
		return "", fmt.Errorf("创建临时文件（目录 %s）: %w", dir, err)
	}
	path := tmp.Name()

	fail := func(err error) (string, error) {
		_ = tmp.Close()
		_ = os.Remove(path)
		return "", err
	}

	if err := tmp.Chmod(0o600); err != nil {
		return fail(fmt.Errorf("设置临时文件权限: %w", err))
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(fmt.Errorf("写入临时文件: %w", err))
	}
	if err := tmp.Sync(); err != nil {
		return fail(fmt.Errorf("同步临时文件: %w", err))
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("关闭临时文件: %w", err)
	}
	return path, nil
}

// Commit 把临时文件替换为 target：设置最终权限与属组、rename、fsync 目录。
// 返回的 warnings 是不致命问题（当前为非 root 运行或属组不存在）。
func Commit(tmpPath, target string, opts Options) ([]string, error) {
	var warns []string

	mode := opts.Mode
	if mode == 0 {
		mode = DefaultMode
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		return nil, fmt.Errorf("设置 %s 权限: %w", target, err)
	}

	if opts.Group != "" {
		// 先查属组是否存在：不存在时无论是否 root 都给出明确警告。
		group, lookupErr := user.LookupGroup(opts.Group)
		switch {
		case lookupErr != nil:
			warns = append(warns, fmt.Sprintf("属组 %q 不存在，跳过 %s 的属组设置", opts.Group, target))
		case os.Geteuid() != 0:
			warns = append(warns, fmt.Sprintf("非 root 运行，跳过 %s 的属组设置（%s）", target, opts.Group))
		default:
			gid, err := strconv.Atoi(group.Gid)
			if err != nil {
				return nil, fmt.Errorf("解析属组 %q 的 gid: %w", opts.Group, err)
			}
			if err := os.Chown(tmpPath, 0, gid); err != nil {
				return nil, fmt.Errorf("设置 %s 属组 %s: %w", target, opts.Group, err)
			}
		}
	}

	if err := os.Rename(tmpPath, target); err != nil {
		return nil, fmt.Errorf("原子替换 %s: %w", target, err)
	}

	dir, err := os.Open(filepath.Dir(target))
	if err != nil {
		return warns, fmt.Errorf("打开目录以同步: %w", err)
	}
	syncErr := dir.Sync()
	closeErr := dir.Close()
	if syncErr != nil {
		return warns, fmt.Errorf("同步目录 %s: %w", filepath.Dir(target), syncErr)
	}
	if closeErr != nil {
		return warns, fmt.Errorf("关闭目录 %s: %w", filepath.Dir(target), closeErr)
	}
	return warns, nil
}
