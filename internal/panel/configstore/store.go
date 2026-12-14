// Package configstore 实现面板侧的配置编辑与「安全下发」（design D15/§16.5，P3）。
//
// 不变量：任何写入 live 的候选配置必须先通过 L1 + 内核原生校验；
// 写入失败/重载失败/探测失败都不得让 live 停在被拒绝的内容上。
package configstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/deploy"
	"github.com/cmsolcn/mirage/internal/fsutil"
	"github.com/cmsolcn/mirage/internal/validate"
)

var (
	// ErrInvalid 表示候选配置未通过 L1/内核校验（对应 HTTP 400）。
	ErrInvalid = errors.New("配置未通过校验")
	// ErrApply 表示下发过程失败（读备份/写 live 等）。
	ErrApply = errors.New("配置下发失败")
	// ErrRolledBack 表示新配置被内核拒绝且已成功回滚（HTTP 500，rolled_back=true）。
	ErrRolledBack = errors.New("配置被拒绝，已回滚")
	// ErrRollbackFailed 表示回滚失败，需要人工介入。
	ErrRollbackFailed = errors.New("回滚失败，需要人工介入")
	// ErrUnavailable 表示未启用面板配置编辑。
	ErrUnavailable = errors.New("配置编辑未启用")
)

// Snapshot 是当前 live 配置的只读快照。
type Snapshot struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Content string `json:"content"`
}

// ApplyResult 是一次 apply 的结果。
type ApplyResult struct {
	Applied           bool       `json:"applied"`
	RolledBack        bool       `json:"rolled_back"`
	Path              string     `json:"path"`
	SHA256Before      string     `json:"sha256_before"`
	SHA256After       string     `json:"sha256_after"`
	ControllerVersion string     `json:"controller_version,omitempty"`
	Message           string     `json:"message"`
	Diff              DiffResult `json:"diff"`
}

// Store 是面板配置编辑的抽象；FileStore 为生产实现，MockStore 为 --mock-core 开发实现。
type Store interface {
	Read(ctx context.Context) (Snapshot, error)
	Validate(ctx context.Context, content []byte) error
	Diff(ctx context.Context, content []byte) (DiffResult, error)
	Apply(ctx context.Context, content []byte, actor string) (ApplyResult, error)
	History(ctx context.Context, limit int) ([]AuditEntry, error)
}

// FileStore 基于真实文件与 mihomo 内核实现 Store。
type FileStore struct {
	// LivePath 是 mihomo live 配置路径。
	LivePath string
	// Binary 是 mihomo 二进制（-t 校验用）。
	Binary string
	// WorkDir 是 mihomo 工作目录（-d，决定相对资源解析）。
	WorkDir string
	// Group 是 live 文件属组（通常 mihomo）。
	Group string
	// HistoryDir 保存 apply 前备份与 audit.jsonl。
	HistoryDir string
	// ValidateTimeout 是 mihomo -t 超时。
	ValidateTimeout time.Duration
	// Controller 用于热重载与探测；为 nil 时仅写文件（离线模式）。
	Controller *deploy.Controller
	// Runner 用于注入 mihomo -t 执行器（测试用；nil 表示真实 exec）。
	Runner validate.Runner
	// Logger 可选。
	Logger *slog.Logger
	// OnStage 可选：apply 过程中阶段回调（validating/writing/reloading/probing）。
	OnStage func(string)
}

// SetOnStage 设置 apply 阶段回调（供 server 展示真实进度）。
func (s *FileStore) SetOnStage(fn func(string)) { s.OnStage = fn }

func (s *FileStore) stage(name string) {
	if s.OnStage != nil {
		s.OnStage(name)
	}
}

// Read 读取当前 live 配置。
func (s *FileStore) Read(ctx context.Context) (Snapshot, error) {
	data, err := os.ReadFile(s.LivePath)
	if err != nil {
		return Snapshot{}, fmt.Errorf("%w: 读取 live 配置: %v", ErrApply, err)
	}
	return Snapshot{Path: s.LivePath, SHA256: shaHex(data), Content: string(data)}, nil
}

// Validate 对候选配置做 L1 + `mihomo -t` 校验。
func (s *FileStore) Validate(ctx context.Context, content []byte) error {
	if err := s.validateL1(content); err != nil {
		return err
	}
	bin, err := validate.ResolveBinary(s.Binary)
	if err != nil {
		return fmt.Errorf("%w: 找不到 mihomo 二进制: %v", ErrInvalid, err)
	}
	tmp, err := fsutil.WriteTemp(s.LivePath, content)
	if err != nil {
		return fmt.Errorf("%w: 写临时文件: %v", ErrApply, err)
	}
	defer os.Remove(tmp)
	if err := validate.Kernel(ctx, validate.KernelOptions{
		Runner:  s.Runner,
		Binary:  bin,
		Config:  tmp,
		WorkDir: s.workdir(),
		Timeout: s.timeout(),
	}); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}

// validateL1 只做本地结构校验（Apply 中与内核校验合并执行，避免重复跑 -t）。
func (s *FileStore) validateL1(content []byte) error {
	if err := validate.L1(content); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}

// Diff 返回候选配置与当前 live 的差异。
func (s *FileStore) Diff(ctx context.Context, content []byte) (DiffResult, error) {
	current, err := os.ReadFile(s.LivePath)
	if err != nil {
		return DiffResult{}, fmt.Errorf("%w: 读取 live 配置: %v", ErrApply, err)
	}
	return Diff(current, content), nil
}

// Apply 执行安全下发：校验 → 备份 → 原子写 → 重载 → 探测，失败自动回滚。
func (s *FileStore) Apply(ctx context.Context, content []byte, actor string) (ApplyResult, error) {
	res := ApplyResult{Path: s.LivePath}
	current, err := os.ReadFile(s.LivePath)
	if err != nil {
		if os.IsNotExist(err) {
			return res, fmt.Errorf("%w: live 配置不存在（%s），请先运行 mirage sync 或 mirage init", ErrApply, s.LivePath)
		}
		return res, fmt.Errorf("%w: 读取 live 配置: %v", ErrApply, err)
	}
	res.Diff = Diff(current, content)
	before, after := shaHex(current), shaHex(content)
	res.SHA256Before, res.SHA256After = before, after

	if bytes.Equal(current, content) {
		res.Message = "内容未变化（no-op），未重载"
		_ = s.audit(actor, "no-op", before, after, res.Diff, res.Message)
		return res, nil
	}
	if len(bytes.TrimSpace(content)) == 0 {
		return res, fmt.Errorf("%w: 配置内容为空", ErrInvalid)
	}
	s.stage("validating")
	if err := s.validateL1(content); err != nil {
		_ = s.audit(actor, "invalid", before, after, res.Diff, err.Error())
		return res, err
	}
	bin, err := validate.ResolveBinary(s.Binary)
	if err != nil {
		return res, fmt.Errorf("%w: 找不到 mihomo 二进制: %v", ErrApply, err)
	}
	tmp, err := fsutil.WriteTemp(s.LivePath, content)
	if err != nil {
		return res, fmt.Errorf("%w: 写临时文件: %v", ErrApply, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmp)
		}
	}()
	if err := validate.Kernel(ctx, validate.KernelOptions{
		Runner:  s.Runner,
		Binary:  bin,
		Config:  tmp,
		WorkDir: s.workdir(),
		Timeout: s.timeout(),
	}); err != nil {
		_ = s.audit(actor, "invalid", before, after, res.Diff, err.Error())
		return res, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	s.stage("writing")
	backup, err := s.backup(current)
	if err != nil {
		return res, fmt.Errorf("%w: 备份当前配置: %v", ErrApply, err)
	}
	if _, err := fsutil.Commit(tmp, s.LivePath, fsutil.Options{Mode: 0o640, Group: s.Group}); err != nil {
		return res, fmt.Errorf("%w: 写入 live: %v", ErrApply, err)
	}
	committed = true
	res.Applied = true

	if s.Controller != nil {
		s.stage("reloading")
		if err := s.Controller.Reload(ctx, s.LivePath); err != nil {
			return s.rollback(ctx, res, backup, actor, fmt.Errorf("热重载失败: %w", err))
		}
		s.stage("probing")
		version, err := s.Controller.Version(ctx)
		if err != nil {
			return s.rollback(ctx, res, backup, actor, fmt.Errorf("controller 探测失败: %w", err))
		}
		res.ControllerVersion = version
	}
	res.Message = "已校验、写入并热重载"
	_ = s.audit(actor, "applied", before, after, res.Diff, res.Message)
	return res, nil
}

// rollback 用 apply 前备份恢复 live 并再次重载。
func (s *FileStore) rollback(ctx context.Context, res ApplyResult, backup, actor string, cause error) (ApplyResult, error) {
	if err := deploy.Rollback(ctx, s.Controller, s.LivePath, backup, fsutil.Options{Mode: 0o640, Group: s.Group}); err != nil {
		res.Message = "回滚失败，需要人工介入"
		_ = s.audit(actor, "rollback-failed", res.SHA256Before, res.SHA256After, res.Diff,
			fmt.Sprintf("%v；回滚失败: %v", cause, err))
		return res, fmt.Errorf("%w: %v；回滚也失败: %v", ErrRollbackFailed, cause, err)
	}
	res.RolledBack = true
	res.Message = "配置被内核拒绝，已回滚到应用前版本"
	_ = s.audit(actor, "rolled-back", res.SHA256Before, res.SHA256After, res.Diff, fmt.Sprintf("%v（已回滚）", cause))
	return res, fmt.Errorf("%w: %v", ErrRolledBack, cause)
}

// History 读取最近审计记录。
func (s *FileStore) History(ctx context.Context, limit int) ([]AuditEntry, error) {
	return ReadAudit(filepath.Join(s.historyDir(), "audit.jsonl"), limit)
}

// backup 把当前 live 内容写入 history 目录（0600）。
func (s *FileStore) backup(current []byte) (string, error) {
	dir := s.historyDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Join(dir, "backup-"+time.Now().Format("20060102-150405.000")+".yaml")
	if err := os.WriteFile(name, current, 0o600); err != nil {
		return "", err
	}
	return name, nil
}

func (s *FileStore) audit(actor, result, before, after string, diff DiffResult, message string) error {
	if strings.TrimSpace(s.HistoryDir) == "" {
		return nil
	}
	return AppendAudit(filepath.Join(s.HistoryDir, "audit.jsonl"), AuditEntry{
		Actor:        actor,
		Action:       "apply",
		Result:       result,
		SHA256Before: before,
		SHA256After:  after,
		DiffHash:     shaHex([]byte(diff.Unified)),
		Message:      message,
	})
}

func (s *FileStore) workdir() string {
	if strings.TrimSpace(s.WorkDir) != "" {
		return s.WorkDir
	}
	return filepath.Dir(s.LivePath)
}

func (s *FileStore) historyDir() string {
	if strings.TrimSpace(s.HistoryDir) != "" {
		return s.HistoryDir
	}
	return filepath.Join(filepath.Dir(s.LivePath), ".mirage-history")
}

func (s *FileStore) timeout() time.Duration {
	if s.ValidateTimeout > 0 {
		return s.ValidateTimeout
	}
	return 10 * time.Second
}

func shaHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
