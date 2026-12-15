// Package syncview 汇总同步器（mirage sync）的最近状态，并支持按配置手动触发一次同步。
//
// 设计：design §16.15（O1）。只读 state.json（结构复用 internal/state）；
// 手动触发的命令来自 panel.yaml 的固定 argv（不经 shell、不接受请求参数）。
package syncview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cmsolcn/mirage/internal/state"
)

const (
	// DefaultTimeout 是手动同步的默认超时（一次完整 sync 足够）。
	DefaultTimeout = 120 * time.Second
	// maxOutputBytes 是返回给面板的运行输出上限，避免大段输出进入响应与日志。
	maxOutputBytes = 4096
)

var (
	// ErrNotConfigured 表示未配置 sync.run_command，不允许从面板触发同步。
	ErrNotConfigured = errors.New("未配置手动同步命令（panel.yaml sync.run_command）")
	// ErrBusy 表示已有一次手动同步在进行。
	ErrBusy = errors.New("已有同步正在进行")
	// ErrTimeout 表示手动同步超过配置的超时时间。
	ErrTimeout = errors.New("同步超时")
)

// Snapshot 是 state.json 的安全子集（不包含订阅用量原始串等无关字段）。
type Snapshot struct {
	LastAttemptAt              string `json:"last_attempt_at,omitempty"`
	LastSuccessAt              string `json:"last_success_at,omitempty"`
	LastResult                 string `json:"last_result,omitempty"`
	LastError                  string `json:"last_error,omitempty"`
	LastConfigSHA256           string `json:"last_config_sha256,omitempty"`
	LastGoodSHA256             string `json:"last_good_sha256,omitempty"`
	ReloadPending              bool   `json:"reload_pending"`
	ProxyCount                 int    `json:"proxy_count"`
	HTTPStatus                 int    `json:"http_status,omitempty"`
	ProfileUpdateIntervalHours int    `json:"profile_update_interval_hours,omitempty"`
	ControllerAddress          string `json:"controller_address,omitempty"`
	ControllerVersion          string `json:"controller_version,omitempty"`
	MihomoBinary               string `json:"mihomo_binary,omitempty"`
	ValidateOK                 bool   `json:"validate_ok"`
}

// LastRun 是面板内手动触发一次同步的结果。
type LastRun struct {
	ExitCode   int    `json:"exit_code"`
	Output     string `json:"output,omitempty"`
	DurationMS int64  `json:"duration_ms"`
	At         string `json:"at"`
	Error      string `json:"error,omitempty"`
}

// Report 是 GET /api/v1/sync 的响应体。
type Report struct {
	Available bool      `json:"available"`
	StateDir  string    `json:"state_dir,omitempty"`
	CanRun    bool      `json:"can_run"`
	Running   bool      `json:"running"`
	State     *Snapshot `json:"state,omitempty"`
	LastRun   *LastRun  `json:"last_run,omitempty"`
	Error     string    `json:"error,omitempty"`
}

// View 是同步状态的只读视图与手动触发器。
type View struct {
	stateDir   string
	runCommand []string
	timeout    time.Duration
	logger     *slog.Logger

	mu      sync.Mutex
	running bool
	lastRun *LastRun
}

// New 创建 View；timeout <= 0 时使用 DefaultTimeout。
func New(stateDir string, runCommand []string, timeout time.Duration, logger *slog.Logger) *View {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &View{
		stateDir:   strings.TrimSpace(stateDir),
		runCommand: append([]string(nil), runCommand...),
		timeout:    timeout,
		logger:     logger,
	}
}

// Status 读取 state.json 并返回报告；读取/解析失败以 Available=false + Error 呈现，不返回错误。
func (v *View) Status() Report {
	rep := Report{StateDir: v.stateDir, CanRun: len(v.runCommand) > 0}
	v.mu.Lock()
	rep.Running = v.running
	if v.lastRun != nil {
		cp := *v.lastRun
		rep.LastRun = &cp
	}
	v.mu.Unlock()
	if v.stateDir == "" {
		rep.Error = "未配置 sync.state_dir"
		return rep
	}
	path := filepath.Join(v.stateDir, "state.json")
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return rep // 尚未运行过同步：available=false 且无错误
		}
		rep.Error = "读取同步状态失败: " + err.Error()
		return rep
	}
	st, err := state.Load(v.stateDir)
	if err != nil {
		rep.Error = "解析同步状态失败: " + err.Error()
		return rep
	}
	rep.Available = true
	rep.State = &Snapshot{
		LastAttemptAt:              st.LastAttemptAt,
		LastSuccessAt:              st.LastSuccessAt,
		LastResult:                 st.LastResult,
		LastError:                  st.LastError,
		LastConfigSHA256:           st.LastConfigSHA256,
		LastGoodSHA256:             st.LastGoodSHA256,
		ReloadPending:              st.ReloadPending,
		ProxyCount:                 st.Source.ProxyCount,
		HTTPStatus:                 st.Source.HTTPStatus,
		ProfileUpdateIntervalHours: st.Source.ProfileUpdateIntervalHours,
		ControllerAddress:          st.Controller.Address,
		ControllerVersion:          st.Controller.Version,
		MihomoBinary:               st.Mihomo.Binary,
		ValidateOK:                 st.Mihomo.ValidateOK,
	}
	return rep
}

// Run 执行一次已配置的手动同步命令并返回结果。
//
// 退出码语义与同步器一致（0/no-op、69、75、78 等）：非零退出码不算 error，由调用方按退出码呈现；
// 只有未配置、并发冲突、超时与启动失败才返回 error。
func (v *View) Run(ctx context.Context) (*LastRun, error) {
	return v.run(ctx, "手动", true)
}

// StartScheduler 启动内置定时同步：首次在 interval 之后触发，此后每 interval 一次。
//
// 复用 Run 的固定 argv、超时、互斥与日志：
//   - 与手动同步/上一轮定时同步并发时跳过（ErrBusy），不排队、不重叠；
//   - 定时触发不写 actions 审计，也不更新 last_run（last_run 仍只表示最近一次手动触发），
//     因此 GET /api/v1/sync 的既有状态投影语义不变；
//   - 日志只记录退出码/耗时/错误（由 run 产生），不记录命令输出，避免输出中的凭据进入日志；
//   - ctx 取消即停止调度；正在执行的同步随 ctx 取消而终止。返回的 channel 在调度循环退出后关闭。
//
// interval <= 0 或未配置 run_command 时不启动，返回已关闭的 channel。
func (v *View) StartScheduler(ctx context.Context, interval time.Duration) <-chan struct{} {
	done := make(chan struct{})
	if interval <= 0 || len(v.runCommand) == 0 {
		if interval > 0 {
			v.logger.Warn("未配置 sync.run_command，内置定时同步未启动")
		}
		close(done)
		return done
	}
	if ctx.Err() != nil {
		close(done)
		return done
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if ctx.Err() != nil {
					return
				}
				_, err := v.run(ctx, "定时", false)
				if err == nil {
					continue
				}
				if errors.Is(err, ErrBusy) {
					v.logger.Info("定时同步跳过：已有同步正在进行", "interval", interval.String())
					continue
				}
				v.logger.Warn("定时同步失败", "error", err)
			}
		}
	}()
	return done
}

// run 是手动与定时同步共用的执行路径；trigger 用于日志前缀，recordLast 控制是否更新 last_run。
func (v *View) run(ctx context.Context, trigger string, recordLast bool) (*LastRun, error) {
	if len(v.runCommand) == 0 {
		return nil, ErrNotConfigured
	}
	v.mu.Lock()
	if v.running {
		v.mu.Unlock()
		return nil, ErrBusy
	}
	v.running = true
	v.mu.Unlock()
	defer func() {
		v.mu.Lock()
		v.running = false
		v.mu.Unlock()
	}()

	start := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, v.timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, v.runCommand[0], v.runCommand[1:]...)
	out := &limitedBuffer{limit: maxOutputBytes}
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()

	res := &LastRun{
		At:         time.Now().Format(time.RFC3339),
		DurationMS: time.Since(start).Milliseconds(),
		Output:     out.String(),
	}
	var failed error
	switch {
	case err == nil:
		res.ExitCode = 0
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		res.ExitCode = -1
		res.Error = fmt.Sprintf("%s（超过 %s）", ErrTimeout.Error(), v.timeout)
		failed = fmt.Errorf("%w: 超过 %s", ErrTimeout, v.timeout)
	case ctx.Err() != nil:
		res.ExitCode = -1
		res.Error = "请求已取消"
		failed = ctx.Err()
	default:
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
			res.Error = "启动同步命令失败: " + err.Error()
			failed = errors.New(res.Error)
		}
	}

	if recordLast {
		v.mu.Lock()
		v.lastRun = res
		v.mu.Unlock()
	}
	v.logger.Info(trigger+"同步完成", "exit_code", res.ExitCode, "duration_ms", res.DurationMS, "error", res.Error)
	if failed != nil {
		return res, failed
	}
	return res, nil
}

// limitedBuffer 最多保留 limit 字节输出，超出部分直接丢弃（不阻塞子进程）。
type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (w *limitedBuffer) Write(p []byte) (int, error) {
	original := len(p)
	if room := w.limit - w.buf.Len(); room > 0 {
		if len(p) > room {
			p = p[:room]
		}
		_, _ = w.buf.Write(p)
	}
	return original, nil
}

// String 返回已保留的输出；被截断时追加提示。
func (w *limitedBuffer) String() string {
	s := strings.TrimSpace(w.buf.String())
	if w.buf.Len() >= w.limit {
		s += "\n…（输出已截断）"
	}
	return s
}
