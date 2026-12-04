package fsutil

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestWriteTempInTargetDir(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.yaml")

	tmp, err := WriteTemp(target, []byte("mixed-port: 7890\n"))
	if err != nil {
		t.Fatalf("WriteTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(tmp) })

	if got := filepath.Dir(tmp); got != dir {
		t.Errorf("临时文件目录 = %q，期望与 target 同目录 %q", got, dir)
	}
	if base := filepath.Base(tmp); !strings.HasPrefix(base, ".config.yaml.tmp-") {
		t.Errorf("临时文件名 = %q，期望前缀 .config.yaml.tmp-", base)
	}
	got, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatalf("读取临时文件: %v", err)
	}
	if string(got) != "mixed-port: 7890\n" {
		t.Errorf("临时文件内容 = %q", got)
	}
	info, err := os.Stat(tmp)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("临时文件权限 = %04o，期望 0600", perm)
	}
}

func TestWriteTempMissingDir(t *testing.T) {
	target := filepath.Join(t.TempDir(), "missing", "config.yaml")
	if _, err := WriteTemp(target, []byte("x")); err == nil {
		t.Fatal("目录不存在时期望错误，得到 nil")
	}
}

func TestCommitReplacesTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(target, []byte("old\n"), 0o640); err != nil {
		t.Fatalf("预写 target: %v", err)
	}
	tmp, err := WriteTemp(target, []byte("new\n"))
	if err != nil {
		t.Fatalf("WriteTemp: %v", err)
	}

	warns, err := Commit(tmp, target, Options{})
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("warnings = %v，期望为空", warns)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("读取 target: %v", err)
	}
	if string(got) != "new\n" {
		t.Errorf("target 内容 = %q，期望 new", got)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o640 {
		t.Errorf("target 权限 = %04o，期望默认 0640", perm)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("Commit 后临时文件应已被 rename 掉，stat err = %v", err)
	}
}

func TestCommitCustomMode(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "candidate.yaml")
	tmp, err := WriteTemp(target, []byte("x\n"))
	if err != nil {
		t.Fatalf("WriteTemp: %v", err)
	}
	if _, err := Commit(tmp, target, Options{Mode: 0o600}); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("权限 = %04o，期望 0600", perm)
	}
}

func TestCommitMissingGroupWarns(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.yaml")
	tmp, err := WriteTemp(target, []byte("x\n"))
	if err != nil {
		t.Fatalf("WriteTemp: %v", err)
	}
	warns, err := Commit(tmp, target, Options{Group: "mirage-no-such-group"})
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if len(warns) == 0 || !strings.Contains(strings.Join(warns, "\n"), "不存在") {
		t.Errorf("warnings = %v，期望提示属组不存在", warns)
	}
}

func TestCommitMissingTemp(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.yaml")
	missing := filepath.Join(dir, ".config.yaml.tmp-missing")
	if _, err := Commit(missing, target, Options{}); err == nil {
		t.Fatal("临时文件不存在时期望错误，得到 nil")
	}
}

// TestCommitGroupOwnership 仅在 root 下验证属组真正生效（CI 中非 root 会跳过，
// 属环境限制而非失败：非 root 的降级行为由生产代码 warning 覆盖）。
func TestCommitGroupOwnership(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("需要 root 才能 chown，非 root 环境跳过（属环境限制）")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "config.yaml")
	tmp, err := WriteTemp(target, []byte("x\n"))
	if err != nil {
		t.Fatalf("WriteTemp: %v", err)
	}
	warns, err := Commit(tmp, target, Options{Group: "root"})
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("warnings = %v，期望为空（root 属组存在）", warns)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("无法读取文件属组信息")
	}
	if st.Gid != 0 {
		t.Errorf("文件 gid = %d，期望 0（root）", st.Gid)
	}
}

// TestCommitRenameFailure 覆盖 rename 失败分支：target 已存在且是目录。
func TestCommitRenameFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "occupied")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatalf("创建占位目录: %v", err)
	}
	tmp, err := WriteTemp(target, []byte("x\n"))
	if err != nil {
		t.Fatalf("WriteTemp: %v", err)
	}
	if _, err := Commit(tmp, target, Options{}); err == nil {
		t.Fatal("target 为目录时期望 rename 失败，得到 nil")
	} else if !strings.Contains(err.Error(), "原子替换") {
		t.Errorf("错误应包含“原子替换”，得到 %v", err)
	}
}
