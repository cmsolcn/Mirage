package cli

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/app"
	"github.com/cmsolcn/mirage/internal/deploy"
	"github.com/cmsolcn/mirage/internal/fetch"
	"github.com/cmsolcn/mirage/internal/log"
	"github.com/cmsolcn/mirage/internal/merge"
	"github.com/cmsolcn/mirage/internal/patch"
	"github.com/cmsolcn/mirage/internal/state"
	"github.com/cmsolcn/mirage/internal/validate"
	"github.com/cmsolcn/mirage/internal/version"
)

// parseFlags 解析子命令参数。第一个返回值是退出码；ok 为 false 表示调用方应立即返回。
func parseFlags(fs *flag.FlagSet, args []string, stderr io.Writer) (code int, ok bool) {
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK, false
		}
		return ExitUsage, false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "mirage %s: 多余的参数 %v\n", fs.Name(), fs.Args())
		return ExitUsage, false
	}
	return ExitOK, true
}

// reportError 打印错误并映射退出码：路径不存在 → 71，其余输入错误 → 65。
func reportError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "mirage: %v\n", err)
	if errors.Is(err, os.ErrPermission) {
		fmt.Fprintln(stderr, "提示：当前用户无权读取输入目录；请以 root 运行（systemd 场景），或用 --dir 指定可读目录")
	}
	if errors.Is(err, app.ErrNotExist) {
		return ExitOSErr
	}
	return ExitDataErr
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	fmt.Fprintf(stdout, "mirage %s\n", version.String())
	fmt.Fprintf(stdout, "  go: %s\n", runtime.Version())
	fmt.Fprintf(stdout, "  platform: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	return ExitOK
}

func runSync(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	var common commonFlags
	common.bind(fs)
	dryRun := fs.Bool("dry-run", false, "只渲染与校验：不写 live、不重载；候选输出到 stdout 或 --output")
	output := fs.String("output", "", "候选 YAML 输出路径（与 --dry-run 连用）")
	noReload := fs.Bool("no-reload", false, "写入 live 但不触发热重载（供开机预同步使用）")
	force := fs.Bool("force", false, "内容未变化时也强制执行")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	if *output != "" && !*dryRun {
		fmt.Fprintln(stderr, "mirage sync: --output 只能与 --dry-run 连用")
		return ExitUsage
	}

	set, warns, err := app.LoadInputs(common.options())
	if err != nil {
		return reportError(stderr, err)
	}
	logger := log.New(stderr, common.verbose)
	for _, w := range warns {
		logger.Warn(w)
	}
	logger.Debug("输入配置加载完成",
		"source_url", log.RedactURL(set.Sources.Source.URL),
		"live_config", set.Sources.Mihomo.ConfigPath,
	)

	// M5 阶段：拉取 → 合并 → 补丁 → L1 校验 → 临时写 → mihomo -t →（非 dry-run）原子替换 live。
	res, err := app.RunSync(context.Background(), set, nil, app.SyncOptions{
		DryRun:   *dryRun,
		NoReload: *noReload,
		Force:    *force,
	})
	if err != nil {
		var fe *fetch.Error
		switch {
		case errors.As(err, &fe) && fe.Kind == fetch.Temporary:
			logger.Error("订阅拉取临时失败（可重试）", "error", err)
			return ExitTempFail
		case errors.Is(err, app.ErrUpstream), errors.As(err, &fe):
			logger.Error("订阅不可用（需人工检查面板/订阅配置）", "error", err)
			return ExitUnavailable
		case errors.Is(err, merge.ErrSemantic):
			logger.Error("候选配置语义检查失败（请检查 overlay 的占位/引用）", "error", err)
			return ExitConfig
		case errors.Is(err, patch.ErrConflict):
			logger.Error("补丁应用失败（请检查 patches.yaml 的 match/set 路径）", "error", err)
			return ExitConfig
		case errors.Is(err, validate.ErrInvalid):
			logger.Error("候选配置未通过内核校验（mihomo -t），live 未改动", "error", err)
			return ExitConfig
		case errors.Is(err, app.ErrLocked):
			logger.Warn("另一个 mirage sync 正在运行，跳过本次", "error", err)
			return ExitTempFail
		case errors.Is(err, app.ErrRolledBack):
			logger.Warn("新配置被拒绝，已回滚到 last-good（临时失败）", "error", err)
			return ExitTempFail
		case errors.Is(err, app.ErrRollbackFailed):
			logger.Error("回滚失败，需要人工介入：检查 last-good 与 state.json，必要时手工恢复 live 后重启 mihomo", "error", err)
			return ExitSoftware
		case errors.Is(err, app.ErrConfig):
			logger.Error("配置缺少下发所需字段，无法安全热重载", "error", err)
			return ExitConfig
		case errors.Is(err, app.ErrNotExist):
			logger.Error("校验环境不可用（找不到 mihomo 二进制）", "error", err)
			return ExitOSErr
		case errors.Is(err, app.ErrIO):
			logger.Error("写入 live 配置失败，live 未改动", "error", err)
			return ExitIOErr
		default:
			logger.Error("sync 失败", "error", err)
			return ExitSoftware
		}
	}

	logger.Info("拉取订阅成功",
		"http_status", res.Metadata.StatusCode,
		"bytes", res.Metadata.ReceivedBytes,
		"profile_update_interval_hours", res.Metadata.ProfileUpdateIntervalHours,
		"proxy_count", res.ProxyCount,
	)
	if res.Validated {
		logger.Info("候选配置通过 L1 + mihomo -t 校验")
	}
	for _, w := range res.Warnings {
		logger.Warn(w)
	}
	if res.KeptLive {
		logger.Warn("本次同步失败但 live 保持不变（--no-reload 策略，退出 0）")
		return ExitOK
	}

	if *dryRun {
		if *output != "" {
			if err := app.WriteCandidate(*output, res.Candidate); err != nil {
				logger.Error("写出候选配置失败", "error", err)
				return ExitIOErr
			}
			logger.Info("候选配置已写出", "path", *output, "bytes", len(res.Candidate))
			return ExitOK
		}
		if _, err := stdout.Write(res.Candidate); err != nil {
			fmt.Fprintf(stderr, "mirage: 输出候选配置失败: %v\n", err)
			return ExitIOErr
		}
		return ExitOK
	}

	// design §10.2 固定摘要行：sync ok: N proxies, sha=xxxxxxxx, reloaded|no-reload|no-op
	action := "reloaded"
	switch {
	case res.NoOp:
		action = "no-op"
	case res.PendingReload:
		action = "no-reload"
	}
	logger.Info(fmt.Sprintf("sync ok: %d proxies, sha=%s, %s", res.ProxyCount, shortSHA(res.Candidate), action),
		"live", res.LivePath, "controller_version", res.ControllerVersion)
	if res.NoOp {
		return ExitOK
	}
	if res.PendingReload {
		logger.Info("live 配置已原子替换", "path", res.LivePath, "bytes", len(res.Candidate))
		logger.Warn("已写入 live 但未热重载（--no-reload）；下次正常 sync 会热重载并更新 last-good")
	} else {
		logger.Info("live 配置已原子替换并热重载成功", "path", res.LivePath, "bytes", len(res.Candidate))
	}
	return ExitOK
}

// shortSHA 返回候选配置 sha256 的前 8 位十六进制（状态/日志摘要用）。
func shortSHA(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:4])
}

// runInit 生成输入配置模板；交互式询问缺失的订阅信息。
func runInit(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	var common commonFlags
	common.bind(fs)
	urlFlag := fs.String("url", "", "订阅 URL（与 --panel-url/--sub-id 二选一）")
	panelURL := fs.String("panel-url", "", "3x-ui 面板地址（与 --sub-id 连用）")
	subID := fs.String("sub-id", "", "订阅 sub-id（与 --panel-url 连用）")
	force := fs.Bool("force", false, "覆盖已存在的输入文件")
	nonInteractive := fs.Bool("non-interactive", false, "不交互，直接按参数生成")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	logger := log.New(stderr, common.verbose)

	opts := app.InitOptions{
		Dir:      common.dir,
		URL:      *urlFlag,
		PanelURL: *panelURL,
		SubID:    *subID,
		Mihomo:   common.mihomo,
		Force:    *force,
	}
	if !*nonInteractive && opts.URL == "" && !(opts.PanelURL != "" && opts.SubID != "") {
		reader := bufio.NewReader(stdin)
		fmt.Fprintln(stderr, "未提供订阅地址，进入交互式配置（留空取消）：")
		panel, ok := promptLine(reader, stderr, "3x-ui 面板地址（如 https://panel.example.com:2096）: ")
		if !ok {
			return ExitUsage
		}
		sub, ok := promptLine(reader, stderr, "订阅 sub-id: ")
		if !ok {
			return ExitUsage
		}
		opts.PanelURL = panel
		opts.SubID = sub
	}

	res, err := app.Init(opts)
	if err != nil {
		switch {
		case errors.Is(err, app.ErrExists), errors.Is(err, app.ErrConfig):
			logger.Error("初始化失败", "error", err)
			return ExitDataErr
		case errors.Is(err, app.ErrIO):
			logger.Error("初始化失败：本地读写错误", "error", err)
			return ExitIOErr
		default:
			logger.Error("初始化失败", "error", err)
			return ExitSoftware
		}
	}
	for _, w := range res.Warnings {
		logger.Warn(w)
	}

	fmt.Fprintf(stdout, "初始化完成：%s\n", res.Dir)
	for _, f := range res.Files {
		fmt.Fprintf(stdout, "  created  %s\n", f)
	}
	fmt.Fprintln(stdout, "")
	fmt.Fprintln(stdout, "下一步：")
	fmt.Fprintf(stdout, "  1) 检查 %s 中的订阅地址与 mihomo.binary\n", filepath.Join(res.Dir, "sources.yaml"))
	fmt.Fprintf(stdout, "  2) 检查 %s 中的 mixed-port/external-controller/secret 与 TUN 设置\n", filepath.Join(res.Dir, "overlay.yaml"))
	fmt.Fprintf(stdout, "  3) sudo mirage sync --dir %s --dry-run   # 预览候选配置\n", res.Dir)
	fmt.Fprintln(stdout, "  4) 按 README 安装 systemd units（deploy/）")
	return ExitOK
}

// promptLine 向 stderr 打印提示并从 stdin 读取一行；空行或 EOF 视为取消。
func promptLine(reader *bufio.Reader, stderr io.Writer, prompt string) (string, bool) {
	fmt.Fprint(stderr, prompt)
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return "", false
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return "", false
	}
	return line, true
}

// runStatus 输出最近同步状态（人类可读或 --json）。
func runStatus(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	var common commonFlags
	common.bind(fs)
	jsonOut := fs.Bool("json", false, "以 JSON 输出（字段与 state.json 对齐，供脚本消费）")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	logger := log.New(stderr, common.verbose)

	set, warns, err := app.LoadInputs(common.options())
	if err != nil {
		return reportError(stderr, err)
	}
	for _, w := range warns {
		logger.Warn(w)
	}

	rep, err := app.Status(context.Background(), set)
	if err != nil {
		logger.Error("读取状态失败", "error", err)
		return ExitOSErr
	}

	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep.State); err != nil {
			fmt.Fprintf(stderr, "mirage: 输出 JSON 失败: %v\n", err)
			return ExitIOErr
		}
		return ExitOK
	}
	printStatus(stdout, rep)
	return ExitOK
}

// printStatus 按 design §10.3 输出人类可读状态。
func printStatus(w io.Writer, rep *app.StatusReport) {
	st := rep.State
	fmt.Fprintln(w, "Mirage status")
	fmt.Fprintf(w, "  state:          %s\n", rep.StatePath)

	attempt := "-"
	if st.LastAttemptAt != "" {
		attempt = fmt.Sprintf("%s (%s)", formatTime(st.LastAttemptAt), orDash(st.LastResult))
	}
	fmt.Fprintf(w, "  last attempt:   %s\n", attempt)
	fmt.Fprintf(w, "  last success:   %s\n", orDash(formatTime(st.LastSuccessAt)))
	fmt.Fprintf(w, "  config sha:     %s (last-good %s)\n", shaPrefix(st.LastConfigSHA256), shaPrefix(st.LastGoodSHA256))

	reload := "no"
	if st.ReloadPending {
		reload = "yes（下次正常 sync 会热重载并更新 last-good）"
	}
	fmt.Fprintf(w, "  reload pending: %s\n", reload)

	switch {
	case rep.ControllerAddress == "":
		fmt.Fprintf(w, "  controller:     -（live 配置不存在或缺少 external-controller）\n")
	case rep.ControllerOnline:
		fmt.Fprintf(w, "  controller:     %s online (%s)\n", rep.ControllerAddress, rep.ControllerVersion)
	default:
		fmt.Fprintf(w, "  controller:     %s offline（%s）\n", rep.ControllerAddress, singleLine(rep.ProbeError))
	}

	fmt.Fprintf(w, "  subscription:   %s\n", subscriptionLine(st.Source))
}

// subscriptionLine 汇总订阅元数据（不含 URL/凭据）。
func subscriptionLine(src state.SourceInfo) string {
	parts := []string{fmt.Sprintf("%d proxies", src.ProxyCount)}
	if src.ProfileUpdateIntervalHours > 0 {
		parts = append(parts, fmt.Sprintf("interval %dh", src.ProfileUpdateIntervalHours))
	}
	if src.SubscriptionUserinfoRaw != "" {
		info := parseUserinfo(src.SubscriptionUserinfoRaw)
		if total := info["total"]; total > 0 {
			used := info["upload"] + info["download"]
			parts = append(parts, fmt.Sprintf("traffic %.1f/%.1f GiB", bytesToGiB(used), bytesToGiB(total)))
		}
		if expire := info["expire"]; expire > 0 {
			parts = append(parts, "expire "+time.Unix(expire, 0).Format("2006-01-02"))
		}
	}
	return strings.Join(parts, ", ")
}

// parseUserinfo 解析 Subscription-Userinfo 的 "k=v; k=v" 形式。
func parseUserinfo(raw string) map[string]int64 {
	out := map[string]int64{}
	for _, part := range strings.Split(raw, ";") {
		key, val, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if err != nil {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(key))] = n
	}
	return out
}

// bytesToGiB 把字节数换算为 GiB。
func bytesToGiB(n int64) float64 { return float64(n) / (1 << 30) }

// formatTime 把 RFC3339 时间转为本地可读格式；解析失败时原样返回。
func formatTime(raw string) string {
	if raw == "" {
		return "-"
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return t.Local().Format("2006-01-02 15:04:05 -0700")
}

// shaPrefix 返回 sha256 十六进制的前 8 位。
func shaPrefix(hexSHA string) string {
	if hexSHA == "" {
		return "-"
	}
	if len(hexSHA) <= 8 {
		return hexSHA
	}
	return hexSHA[:8]
}

// singleLine 把错误压成单行并截断，避免状态输出被换行破坏。
func singleLine(msg string) string {
	msg = strings.TrimSpace(strings.ReplaceAll(msg, "\n", " "))
	if len(msg) > 120 {
		msg = msg[:120] + "…"
	}
	return msg
}

// orDash 空字符串显示为 "-"。
func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// runRollback 用 last-good 覆盖 live 并热重载（人工恢复路径）。
func runRollback(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	var common commonFlags
	common.bind(fs)
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	logger := log.New(stderr, common.verbose)

	set, warns, err := app.LoadInputs(common.options())
	if err != nil {
		return reportError(stderr, err)
	}
	for _, w := range warns {
		logger.Warn(w)
	}

	rep, err := app.Rollback(context.Background(), set)
	if err != nil {
		switch {
		case errors.Is(err, app.ErrNotExist):
			logger.Error("回滚失败", "error", err)
			return ExitOSErr
		case errors.Is(err, app.ErrConfig):
			logger.Error("回滚失败", "error", err)
			return ExitDataErr
		case errors.Is(err, deploy.ErrRollback):
			logger.Error("回滚后重载失败，需要人工介入：检查 last-good 与 state.json，必要时手工恢复 live 后重启 mihomo", "error", err)
			return ExitSoftware
		case errors.Is(err, app.ErrIO):
			logger.Error("回滚失败：本地读写错误", "error", err)
			return ExitIOErr
		default:
			logger.Error("回滚失败", "error", err)
			return ExitSoftware
		}
	}

	logger.Info("已回滚到 last-good 并热重载", "live", rep.LivePath, "controller", rep.ControllerAddress)
	fmt.Fprintf(stdout, "已回滚：%s（%d 字节，已热重载）\n", rep.LivePath, rep.Bytes)
	return ExitOK
}
