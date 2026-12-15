package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/config"
	"github.com/cmsolcn/mirage/internal/deploy"
	"github.com/cmsolcn/mirage/internal/fetch"
	"github.com/cmsolcn/mirage/internal/fsutil"
	"github.com/cmsolcn/mirage/internal/merge"
	"github.com/cmsolcn/mirage/internal/patch"
	"github.com/cmsolcn/mirage/internal/state"
	"github.com/cmsolcn/mirage/internal/validate"
)

// ErrUpstream 表示订阅内容不可用（非 YAML / HTML 错误页 / proxies 缺失），
// CLI 映射为退出码 69。拉取层的失败由 fetch.Error 单独分类。
var ErrUpstream = errors.New("订阅内容不可用")

// ErrIO 表示本地写入/替换失败（临时文件、rename、fsync、state 目录），CLI 映射退出码 74。
var ErrIO = errors.New("本地文件写入失败")

// ErrConfig 表示渲染后的配置缺少下发所需字段（external-controller/mixed-port），
// 无法安全热重载；CLI 映射退出码 65。
var ErrConfig = errors.New("配置无法安全下发")

// ErrLocked 表示状态目录的 flock 被其他 sync 持有，CLI 映射退出码 75。
var ErrLocked = errors.New("另一个 mirage sync 正在运行（文件锁被占用）")

// ErrRolledBack 表示新配置被内核拒绝或探测失败，已用 last-good 回滚，CLI 映射退出码 75。
var ErrRolledBack = errors.New("新配置被拒绝，已回滚到 last-good")

// ErrRollbackFailed 表示回滚本身也失败，需要人工介入，CLI 映射退出码 70。
var ErrRollbackFailed = errors.New("回滚失败，需要人工介入")

// SyncOptions 是 sync 子命令的运行时选项。
type SyncOptions struct {
	DryRun   bool
	Output   string
	NoReload bool
	Force    bool
	// Kernel 为 nil 时使用真实 os/exec 执行 mihomo；测试可注入 stub。
	Kernel validate.Runner
}

// SyncResult 是 sync 流水线的产出。
type SyncResult struct {
	Metadata   fetch.Metadata
	ProxyCount int
	Candidate  []byte   // 补丁后的候选配置（已确定性渲染）
	Warnings   []string // 非致命问题（默认分组、属组不存在、state 写入失败等）
	Validated  bool     // 是否已通过 L1 + mihomo -t 校验
	LivePath   string   // live 配置文件路径
	// LiveWritten 表示本次已把候选配置原子替换到 LivePath（--dry-run / no-op 时为 false）。
	LiveWritten bool
	// NoOp 表示内容未变化且 controller 健康，本次未重写/重载（design D10）。
	NoOp bool
	// Reloaded 表示已成功热重载并通过探测。
	Reloaded bool
	// PendingReload 表示本次只写 live 未重载（--no-reload / reload.mode=none）。
	PendingReload bool
	// ControllerVersion 是重载后 GET /version 得到的版本（探测关闭时为空）。
	ControllerVersion string
	// KeptLive 表示拉取/校验失败但 --no-reload 策略下保留了现有 live（design §7.3）。
	// 此时 RunSync 返回 nil error（CLI 退出 0），CLI 不得打印"已替换/已重载"成功摘要。
	KeptLive bool
}

// rendered 是候选配置渲染并通过 L1 校验后的中间结果。
type rendered struct {
	result     *SyncResult
	final      map[string]any
	controller *deploy.Controller
	// 可选连通性探测参数（design §9.3）。
	connectEnabled bool
	connectURL     string
	connectPort    int
	connectTimeout time.Duration
}

// RunSync 执行 design §7.1 的完整流水线：
// 拉取 → 解析 → overlay 合并 → 节点补丁 → L1 校验 → 幂等判定 → 写临时文件
// → mihomo -t 内核校验 → 原子替换 live → 热重载 → 探测 → 提交 state/last-good。
// 失败路径遵循"失败不炸线"：校验失败 live 不变；重载/探测失败自动回滚 last-good。
func RunSync(ctx context.Context, set *config.Set, httpClient fetch.Doer, opts SyncOptions) (*SyncResult, error) {
	if set == nil || set.Sources == nil {
		return nil, fmt.Errorf("%w: 输入配置为空", ErrNotExist)
	}
	livePath := set.Sources.Mihomo.ConfigPath
	stateDir := set.Sources.State.Dir
	withReload := !opts.NoReload && set.Sources.Reload.Mode != "none"

	// --dry-run：只渲染 + L1 +（二进制可用时）内核校验，不写 live、不重载、不动 state。
	if opts.DryRun {
		r, err := renderCandidate(ctx, set, httpClient, livePath)
		if err != nil {
			return nil, err
		}
		tmp, err := validateCandidate(ctx, set, r, opts)
		if err != nil {
			if errors.Is(err, ErrNotExist) {
				r.result.Warnings = append(r.result.Warnings, "未找到 mihomo 二进制，--dry-run 降级为仅 L1 检查")
				return r.result, nil
			}
			return nil, err
		}
		_ = os.Remove(tmp)
		return r.result, nil
	}

	// 步骤 0（design §7.1）：文件锁 + state.json。
	lock, err := state.Acquire(stateDir)
	if err != nil {
		if errors.Is(err, state.ErrLocked) {
			return nil, fmt.Errorf("%w: %v", ErrLocked, err)
		}
		return nil, fmt.Errorf("%w: 获取文件锁: %v", ErrIO, err)
	}
	defer func() { _ = lock.Release() }()

	st, err := state.Load(stateDir)
	if err != nil {
		return nil, fmt.Errorf("%w: 读取 state.json: %v", ErrIO, err)
	}
	st.Schema = state.Schema
	st.MarkAttempt(time.Now())

	r, err := renderCandidate(ctx, set, httpClient, livePath)
	if err != nil {
		warns := saveFailure(stateDir, st, err)
		if !withReload && liveExists(livePath) {
			warns = append(warns, fmt.Sprintf("同步失败但 live 保持不变（--no-reload 策略，退出 0）: %v", err))
			return &SyncResult{Warnings: warns, KeptLive: true}, nil
		}
		return nil, err
	}
	st.Source = sourceInfo(r.result)

	// 下发所需字段在写 live 之前确认（避免写了 live 却无法重载）。
	if withReload {
		if r.controller, err = controllerFor(set, r.final); err != nil {
			_ = saveFailure(stateDir, st, err)
			return nil, err
		}
		if err := r.configureConnectivity(set); err != nil {
			_ = saveFailure(stateDir, st, err)
			return nil, err
		}
	}

	sha := shaHex(r.result.Candidate)

	// 步骤 6（design §7.1）：幂等判定。内容相同 + 无待重载 + controller 健康 → no-op。
	if !opts.Force && st.LastConfigSHA256 == sha && !st.ReloadPending && fileSHA(livePath) == sha {
		healthy, ver := true, ""
		if withReload {
			ver, healthy = controllerVersion(ctx, r.controller)
		}
		if healthy {
			st.MarkSuccess(time.Now(), state.ResultNoOp)
			st.LastConfigSHA256 = sha
			r.result.NoOp = true
			r.result.ControllerVersion = ver
			r.result.Warnings = append(r.result.Warnings, saveWarnings(stateDir, st)...)
			return r.result, nil
		}
	}

	// 步骤 7–9：写临时文件 → 内核校验 → 原子替换 live。
	tmpPath, err := validateCandidate(ctx, set, r, opts)
	if err != nil {
		warns := saveFailure(stateDir, st, err)
		if !withReload && liveExists(livePath) {
			warns = append(warns, fmt.Sprintf("同步失败但 live 保持不变（--no-reload 策略，退出 0）: %v", err))
			return &SyncResult{Warnings: warns, KeptLive: true}, nil
		}
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpPath)
		}
	}()
	commitWarns, err := fsutil.Commit(tmpPath, livePath, fsutil.Options{
		Mode:  fsutil.DefaultMode,
		Group: set.Sources.Mihomo.Group,
	})
	if err != nil {
		err = fmt.Errorf("%w: %v", ErrIO, err)
		warns := saveFailure(stateDir, st, err)
		return nil, errors.Join(err, warningsError(warns))
	}
	committed = true
	r.result.LiveWritten = true
	r.result.Warnings = append(r.result.Warnings, commitWarns...)

	// --no-reload / reload.mode=none：只写文件，置 reload_pending，必要时播种 last-good。
	if !withReload {
		st.ReloadPending = true
		st.LastConfigSHA256 = sha
		if _, statErr := os.Stat(state.LastGoodPath(stateDir)); errors.Is(statErr, os.ErrNotExist) {
			if werr := writeLastGood(stateDir, r.result.Candidate); werr != nil {
				r.result.Warnings = append(r.result.Warnings, "播种 last-good 失败: "+werr.Error())
			} else {
				st.LastGoodSHA256 = sha
			}
		}
		st.LastResult = state.ResultNoReload
		st.LastError = ""
		r.result.PendingReload = true
		r.result.Warnings = append(r.result.Warnings, "live 已写入但未热重载（--no-reload / reload.mode=none）；下次正常 sync 会热重载并更新 last-good")
		r.result.Warnings = append(r.result.Warnings, saveWarnings(stateDir, st)...)
		return r.result, nil
	}

	// 步骤 10（design §7.1）：热重载。
	if err := r.controller.Reload(ctx, livePath); err != nil {
		return r.rollback(ctx, set, stateDir, st, "热重载失败", err)
	}

	// 步骤 11（design §7.1）：探测。controller GET /version；可选经 mixed-port 连通性探测。
	version := ""
	if set.Sources.Reload.Probe.Controller {
		if version, err = r.controller.Version(ctx); err != nil {
			return r.rollback(ctx, set, stateDir, st, "controller 探测失败", err)
		}
	}
	if r.connectEnabled {
		client := deploy.NewProxyClient(fmt.Sprintf("127.0.0.1:%d", r.connectPort), r.connectTimeout)
		if err := deploy.ProbeConnectivity(ctx, r.connectURL, client); err != nil {
			return r.rollback(ctx, set, stateDir, st, "连通性探测失败", err)
		}
	}

	// 步骤 12（design §7.1）：更新 last-good 与 state。
	if err := writeLastGood(stateDir, r.result.Candidate); err != nil {
		r.result.Warnings = append(r.result.Warnings, "写入 last-good 失败: "+err.Error())
	} else {
		st.LastGoodSHA256 = sha
	}
	st.LastConfigSHA256 = sha
	st.ReloadPending = false
	st.MarkSuccess(time.Now(), state.ResultOK)
	st.Controller = state.ControllerInfo{Address: r.controller.Address, Version: version}
	st.Mihomo = state.MihomoInfo{Binary: set.Sources.Mihomo.Binary, ValidateOK: true}
	r.result.Reloaded = true
	r.result.ControllerVersion = version
	r.result.Warnings = append(r.result.Warnings, saveWarnings(stateDir, st)...)
	return r.result, nil
}

// renderCandidate 执行步骤 1–5：拉取 → 解析 → 合并 → 补丁 → 渲染 → L1。
func renderCandidate(ctx context.Context, set *config.Set, httpClient fetch.Doer, livePath string) (*rendered, error) {
	src := set.Sources.Source
	baseBytes, metadata, sourceWarns, err := prepareSource(ctx, src, httpClient)
	if err != nil {
		return nil, err
	}

	base, err := merge.Parse(baseBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	if _, ok := base["proxies"]; !ok {
		return nil, fmt.Errorf("%w: 订阅缺少非空 proxies 数组", ErrUpstream)
	}

	final, warns, err := merge.Merge(base, set.Overlay)
	if err != nil {
		if errors.Is(err, merge.ErrUpstream) {
			return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
		}
		return nil, err
	}

	if set.Patches != nil {
		proxies, ok := final["proxies"].([]any)
		if !ok {
			return nil, fmt.Errorf("%w: 合并结果缺少 proxies 数组", ErrUpstream)
		}
		patched, err := patch.Apply(proxies, set.Patches)
		if err != nil {
			return nil, err
		}
		final["proxies"] = patched
	}

	candidate, err := merge.Render(final)
	if err != nil {
		return nil, err
	}
	if err := validate.L1(candidate); err != nil {
		return nil, err
	}
	proxies, _ := final["proxies"].([]any)

	allWarns := make([]string, 0, len(sourceWarns)+len(warns))
	allWarns = append(allWarns, sourceWarns...)
	allWarns = append(allWarns, warns...)
	return &rendered{
		result: &SyncResult{
			Metadata:   metadata,
			ProxyCount: len(proxies),
			Candidate:  candidate,
			Warnings:   allWarns,
			LivePath:   livePath,
		},
		final: final,
	}, nil
}

// validateCandidate 写同目录临时文件并执行 mihomo -t；返回临时文件路径（调用方提交或删除）。
func validateCandidate(ctx context.Context, set *config.Set, r *rendered, opts SyncOptions) (string, error) {
	binary, err := validate.ResolveBinary(set.Sources.Mihomo.Binary)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNotExist, err)
	}
	tmpPath, err := fsutil.WriteTemp(r.result.LivePath, r.result.Candidate)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrIO, err)
	}
	if err := validate.Kernel(ctx, validate.KernelOptions{
		Runner:  opts.Kernel,
		Binary:  binary,
		Config:  tmpPath,
		WorkDir: filepath.Dir(r.result.LivePath),
		Timeout: time.Duration(set.Sources.Validate.Timeout),
	}); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	r.result.Validated = true
	return tmpPath, nil
}

// controllerFor 从渲染后的配置提取 controller 地址与 secret（design §6.3 overlay 字段）。
func controllerFor(set *config.Set, final map[string]any) (*deploy.Controller, error) {
	addr := stringValue(final["external-controller"])
	if addr == "" {
		return nil, fmt.Errorf("%w: 渲染后的配置缺少 external-controller（请在 overlay.yaml 配置，或设置 sources.yaml reload.mode: none）", ErrConfig)
	}
	return deploy.NewController(addr, stringValue(final["secret"]), nil, time.Duration(set.Sources.Reload.Timeout)), nil
}

// configureConnectivity 解析可选的连通性探测参数（design §9.3，默认关闭）。
func (r *rendered) configureConnectivity(set *config.Set) error {
	probe := set.Sources.Reload.Probe.Connectivity
	if !probe.Enabled {
		return nil
	}
	port := intValue(r.final["mixed-port"])
	if port <= 0 {
		return fmt.Errorf("%w: 启用了连通性探测但渲染后的配置缺少 mixed-port", ErrConfig)
	}
	r.connectEnabled = true
	r.connectURL = probe.URL
	r.connectPort = port
	r.connectTimeout = time.Duration(probe.Timeout)
	return nil
}

// rollback 用 last-good 回滚 live 并再次热重载（design §8.2）。
func (r *rendered) rollback(ctx context.Context, set *config.Set, stateDir string, st *state.State, step string, cause error) (*SyncResult, error) {
	rbErr := deploy.Rollback(ctx, r.controller, r.result.LivePath, state.LastGoodPath(stateDir), fsutil.Options{
		Mode:  fsutil.DefaultMode,
		Group: set.Sources.Mihomo.Group,
	})
	if rbErr != nil {
		st.MarkFailure(state.ResultError, sanitizeErr(fmt.Errorf("%s: %v；回滚失败: %v", step, cause, rbErr)))
		_ = saveWarnings(stateDir, st)
		return nil, fmt.Errorf("%w: %s: %v；回滚也失败: %v。请检查 `mirage status` 与 %s，必要时手工恢复 live 后 `systemctl restart mihomo`",
			ErrRollbackFailed, step, cause, rbErr, state.LastGoodPath(stateDir))
	}
	st.MarkFailure(state.ResultRolledBack, sanitizeErr(fmt.Errorf("%s: %v", step, cause)))
	st.ReloadPending = false
	_ = saveWarnings(stateDir, st)
	return nil, fmt.Errorf("%w: %s: %v", ErrRolledBack, step, cause)
}

// saveFailure 记录失败到 state 并返回 state 写入警告。
func saveFailure(stateDir string, st *state.State, err error) []string {
	st.MarkFailure(classifyFailure(err), sanitizeErr(err))
	return saveWarnings(stateDir, st)
}

// saveWarnings 持久化 state；失败只返回警告，不影响主流程（live 已安全更新）。
func saveWarnings(stateDir string, st *state.State) []string {
	if err := st.Save(stateDir); err != nil {
		return []string{"写入 state.json 失败: " + err.Error()}
	}
	return nil
}

// classifyFailure 把错误映射为 state.last_result 的取值（design §10.1）。
func classifyFailure(err error) string {
	var fe *fetch.Error
	switch {
	case errors.Is(err, ErrUpstream), errors.As(err, &fe):
		return state.ResultSourceUnavailable
	case errors.Is(err, merge.ErrSemantic), errors.Is(err, patch.ErrConflict), errors.Is(err, validate.ErrInvalid):
		return state.ResultInvalid
	case errors.Is(err, ErrNotExist):
		return state.ResultEnvError
	case errors.Is(err, ErrIO):
		return state.ResultIOError
	case errors.Is(err, ErrConfig):
		return state.ResultConfigError
	default:
		return state.ResultError
	}
}

// sourceInfo 从拉取结果生成 state.source（design §10.1）。
func sourceInfo(res *SyncResult) state.SourceInfo {
	return state.SourceInfo{
		HTTPStatus:                 res.Metadata.StatusCode,
		ProfileUpdateIntervalHours: res.Metadata.ProfileUpdateIntervalHours,
		SubscriptionUserinfoRaw:    res.Metadata.SubscriptionUserinfo,
		ProxyCount:                 res.ProxyCount,
	}
}

// writeLastGood 原子写入 last-good.yaml（0600，state 目录内）。
func writeLastGood(stateDir string, data []byte) error {
	path := state.LastGoodPath(stateDir)
	tmp, err := fsutil.WriteTemp(path, data)
	if err != nil {
		return err
	}
	if _, err := fsutil.Commit(tmp, path, fsutil.Options{Mode: 0o600}); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// controllerHealthy 判断 controller 是否在线（幂等判定的前提之一）。
func controllerVersion(ctx context.Context, c *deploy.Controller) (string, bool) {
	if c == nil {
		return "", true
	}
	v, err := c.Version(ctx)
	return v, err == nil
}

// liveExists 判断 live 配置是否存在且可读（--no-reload 失败策略用）。
func liveExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// fileSHA 返回文件的 sha256（不存在/不可读时为空串）。
func fileSHA(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// shaHex 返回数据的 sha256 十六进制。
func shaHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// sanitizeErr 把错误压成单行、截断后的摘要（state/日志用，避免超长与换行）。
func sanitizeErr(err error) string {
	if err == nil {
		return ""
	}
	text := strings.Join(strings.Fields(err.Error()), " ")
	const limit = 500
	if len(text) > limit {
		text = text[:limit] + "…"
	}
	return text
}

// warningsError 把警告包装为 error（提交失败时与主错误合并返回）。
func warningsError(warns []string) error {
	if len(warns) == 0 {
		return nil
	}
	return errors.New(strings.Join(warns, "；"))
}

// stringValue 读取字符串字段。
func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

// intValue 读取整数配置值（YAML 解码可能是 int/int64/float64）。
func intValue(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

// WriteCandidate 把候选配置写入 path：同目录临时文件 → chmod 0600 → fsync → rename。
// 用于 sync --dry-run --output。
func WriteCandidate(path string, data []byte) error {
	tmp, err := fsutil.WriteTemp(path, data)
	if err != nil {
		return fmt.Errorf("写出候选配置: %w", err)
	}
	if _, err := fsutil.Commit(tmp, path, fsutil.Options{Mode: 0o600}); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写出候选配置: %w", err)
	}
	return nil
}
