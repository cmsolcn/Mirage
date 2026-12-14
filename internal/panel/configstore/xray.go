package configstore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/fsutil"
	"github.com/cmsolcn/mirage/internal/validate"
)

// XrayStoreOptions 是 Xray 配置下发所需的依赖（进程/探测可注入以便测试）。
type XrayStoreOptions struct {
	// LivePath 是 xray live 配置（JSON）路径。
	LivePath string
	// Binary 是 xray 可执行文件（`xray run -test` 校验用）。
	Binary string
	// Group 是 live 文件属组（通常 xray 或不设置）。
	Group string
	// HistoryDir 保存备份与 audit.jsonl。
	HistoryDir string
	// ValidateTimeout 是 `xray run -test` 超时。
	ValidateTimeout time.Duration
	// RestartArgv 是重启内核的命令（默认 systemctl restart xray）。
	RestartArgv []string
	// RestartTimeout 是重启命令超时（默认 30s）。
	RestartTimeout time.Duration
	// Restart 可注入重启实现（测试用；nil 表示执行 RestartArgv）。
	Restart func(ctx context.Context) error
	// Probe 是重启后的健康探测（通常为 xray.Probe；nil 表示跳过探测并记录）。
	Probe func(ctx context.Context) error
	// Runner 可注入 `xray run -test` 执行器（测试用；nil 表示真实 exec）。
	Runner validate.Runner
	// Logger 可选。
	Logger *slog.Logger
}

// XrayStore 实现 Store：Xray JSON 配置的校验 → 备份 → 原子写 → 重启 → 探测 → 回滚。
//
// 不变量（design D15/§16.6）：写入失败/重启失败/探测失败都不会让 live 停在被拒绝的内容上。
type XrayStore struct {
	opts XrayStoreOptions
}

var _ Store = (*XrayStore)(nil)

// NewXrayStore 创建 Xray 配置仓库。
func NewXrayStore(opts XrayStoreOptions) *XrayStore {
	return &XrayStore{opts: opts}
}

// Read 读取当前 live 配置。
func (s *XrayStore) Read(ctx context.Context) (Snapshot, error) {
	data, err := os.ReadFile(s.opts.LivePath)
	if err != nil {
		return Snapshot{}, fmt.Errorf("%w: 读取 live 配置: %v", ErrApply, err)
	}
	return Snapshot{Path: s.opts.LivePath, SHA256: shaHex(data), Content: string(data)}, nil
}

// Validate 对候选配置做 JSON 解析 + `xray run -test -c` 校验。
func (s *XrayStore) Validate(ctx context.Context, content []byte) error {
	return s.validateContent(ctx, content)
}

// Diff 返回候选配置与当前 live 的差异。
func (s *XrayStore) Diff(ctx context.Context, content []byte) (DiffResult, error) {
	current, err := os.ReadFile(s.opts.LivePath)
	if err != nil {
		return DiffResult{}, fmt.Errorf("%w: 读取 live 配置: %v", ErrApply, err)
	}
	return Diff(current, content), nil
}

// Apply 执行安全下发：校验 → 备份 → 原子写 → 重启 → 探测，失败自动回滚。
func (s *XrayStore) Apply(ctx context.Context, content []byte, actor string) (ApplyResult, error) {
	res := ApplyResult{Path: s.opts.LivePath}
	current, err := os.ReadFile(s.opts.LivePath)
	if err != nil {
		if os.IsNotExist(err) {
			return res, fmt.Errorf("%w: live 配置不存在（%s），请先部署 xray 配置", ErrApply, s.opts.LivePath)
		}
		return res, fmt.Errorf("%w: 读取 live 配置: %v", ErrApply, err)
	}
	res.Diff = Diff(current, content)
	before, after := shaHex(current), shaHex(content)
	res.SHA256Before, res.SHA256After = before, after
	if bytes.Equal(current, content) {
		res.Message = "内容未变化（no-op），未重启"
		_ = s.audit(actor, "no-op", before, after, res.Diff, res.Message)
		return res, nil
	}
	if err := s.validateContent(ctx, content); err != nil {
		_ = s.audit(actor, "invalid", before, after, res.Diff, err.Error())
		return res, err
	}
	backup, err := s.backup(current)
	if err != nil {
		return res, fmt.Errorf("%w: 备份当前配置: %v", ErrApply, err)
	}
	tmp, err := fsutil.WriteTemp(s.opts.LivePath, content)
	if err != nil {
		return res, fmt.Errorf("%w: 写临时文件: %v", ErrApply, err)
	}
	if _, err := fsutil.Commit(tmp, s.opts.LivePath, fsutil.Options{Mode: 0o640, Group: s.opts.Group}); err != nil {
		return res, fmt.Errorf("%w: 写入 live: %v", ErrApply, err)
	}
	res.Applied = true
	if err := s.restart(ctx); err != nil {
		return s.rollback(ctx, res, backup, actor, fmt.Errorf("重启 xray 失败: %w", err))
	}
	if err := s.probe(ctx); err != nil {
		return s.rollback(ctx, res, backup, actor, fmt.Errorf("健康探测失败: %w", err))
	}
	res.Message = "已校验、写入、重启并探测通过"
	_ = s.audit(actor, "applied", before, after, res.Diff, res.Message)
	return res, nil
}

// History 读取最近审计记录。
func (s *XrayStore) History(ctx context.Context, limit int) ([]AuditEntry, error) {
	return ReadAudit(filepath.Join(s.historyDir(), "audit.jsonl"), limit)
}

func (s *XrayStore) validateContent(ctx context.Context, content []byte) error {
	if len(bytes.TrimSpace(content)) == 0 {
		return fmt.Errorf("%w: 配置内容为空", ErrInvalid)
	}
	var doc map[string]any
	if err := json.Unmarshal(content, &doc); err != nil {
		return fmt.Errorf("%w: JSON 解析失败: %v", ErrInvalid, err)
	}
	bin, err := validate.ResolveBinary(s.opts.Binary)
	if err != nil {
		return fmt.Errorf("%w: 找不到 xray 二进制: %v", ErrInvalid, err)
	}
	// xray 根据文件扩展名判断配置格式，临时文件必须以 .json 结尾。
	tmp, err := os.CreateTemp(filepath.Dir(s.opts.LivePath), ".mirage-xray-*.json")
	if err != nil {
		return fmt.Errorf("%w: 写临时文件: %v", ErrApply, err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("%w: 设置临时文件权限: %v", ErrApply, err)
	}
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("%w: 写临时文件: %v", ErrApply, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("%w: 关闭临时文件: %v", ErrApply, err)
	}
	cctx, cancel := context.WithTimeout(ctx, s.validateTimeout())
	defer cancel()
	runner := s.opts.Runner
	if runner == nil {
		runner = validate.ExecRunner{}
	}
	stdout, stderr, err := runner.Run(cctx, bin, "run", "-test", "-c", tmpPath)
	if err != nil {
		msg := strings.TrimSpace(string(stdout) + " " + string(stderr))
		if len(msg) > 400 {
			msg = msg[:400] + "…"
		}
		return fmt.Errorf("%w: xray 配置校验失败: %v（%s）", ErrInvalid, err, msg)
	}
	return nil
}

func (s *XrayStore) restart(ctx context.Context) error {
	if s.opts.Restart != nil {
		return s.opts.Restart(ctx)
	}
	argv := s.opts.RestartArgv
	if len(argv) == 0 {
		argv = []string{"systemctl", "restart", "xray"}
	}
	cctx, cancel := context.WithTimeout(ctx, s.restartTimeout())
	defer cancel()
	cmd := exec.CommandContext(cctx, argv[0], argv[1:]...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		return fmt.Errorf("执行 %v: %v（%s）", argv, err, msg)
	}
	return nil
}

func (s *XrayStore) probe(ctx context.Context) error {
	if s.opts.Probe == nil {
		return nil
	}
	return s.opts.Probe(ctx)
}

// rollback 用 apply 前备份恢复 live 并再次重启/探测。
func (s *XrayStore) rollback(ctx context.Context, res ApplyResult, backup, actor string, cause error) (ApplyResult, error) {
	restored := false
	if data, err := os.ReadFile(backup); err == nil {
		if tmp, werr := fsutil.WriteTemp(s.opts.LivePath, data); werr == nil {
			if _, cerr := fsutil.Commit(tmp, s.opts.LivePath, fsutil.Options{Mode: 0o640, Group: s.opts.Group}); cerr == nil {
				restored = true
			}
		}
	}
	failure := cause
	if !restored {
		failure = fmt.Errorf("%v；读取/恢复备份失败", cause)
	} else if err := s.restart(ctx); err != nil {
		failure = fmt.Errorf("%v；回滚后重启失败: %v", cause, err)
	} else if err := s.probe(ctx); err != nil {
		failure = fmt.Errorf("%v；回滚后探测失败: %v", cause, err)
	} else {
		res.RolledBack = true
		res.Message = "配置被内核拒绝，已回滚到应用前版本"
		_ = s.audit(actor, "rolled-back", res.SHA256Before, res.SHA256After, res.Diff,
			fmt.Sprintf("%v（已回滚）", cause))
		return res, fmt.Errorf("%w: %v", ErrRolledBack, cause)
	}
	res.Message = "回滚失败，需要人工介入"
	_ = s.audit(actor, "rollback-failed", res.SHA256Before, res.SHA256After, res.Diff, failure.Error())
	return res, fmt.Errorf("%w: %v", ErrRollbackFailed, failure)
}

func (s *XrayStore) backup(current []byte) (string, error) {
	dir := s.historyDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Join(dir, "backup-"+time.Now().Format("20060102-150405.000")+".json")
	if err := os.WriteFile(name, current, 0o600); err != nil {
		return "", err
	}
	return name, nil
}

func (s *XrayStore) audit(actor, result, before, after string, diff DiffResult, message string) error {
	if strings.TrimSpace(s.opts.HistoryDir) == "" {
		return nil
	}
	return AppendAudit(filepath.Join(s.opts.HistoryDir, "audit.jsonl"), AuditEntry{
		Actor:        actor,
		Action:       "apply",
		Result:       result,
		SHA256Before: before,
		SHA256After:  after,
		DiffHash:     shaHex([]byte(diff.Unified)),
		Message:      message,
	})
}

func (s *XrayStore) historyDir() string {
	if strings.TrimSpace(s.opts.HistoryDir) != "" {
		return s.opts.HistoryDir
	}
	return filepath.Join(filepath.Dir(s.opts.LivePath), ".mirage-history")
}

func (s *XrayStore) validateTimeout() time.Duration {
	if s.opts.ValidateTimeout > 0 {
		return s.opts.ValidateTimeout
	}
	return 10 * time.Second
}

func (s *XrayStore) restartTimeout() time.Duration {
	if s.opts.RestartTimeout > 0 {
		return s.opts.RestartTimeout
	}
	return 30 * time.Second
}
