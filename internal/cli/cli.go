// Package cli 解析命令行参数、分派子命令并把错误映射为退出码。
package cli

import (
	"fmt"
	"io"
)

const usageText = `Mirage — 把 3x-ui 订阅安全地同步成本机 mihomo 配置

用法:
  mirage <命令> [参数]

命令:
  init       生成输入配置模板（sources/overlay/patches）
  sync       拉取、合并、校验并下发配置
  serve      启动自研管理面板（阶段二，mihomo/Xray）
  status     查看最近同步状态与 controller 健康
  rollback   回滚到 last-good 配置并重载
  version    打印版本信息

使用 "mirage <命令> -h" 查看命令参数。
`

// Run 解析 args 并执行对应子命令，返回进程退出码。
// stdout 仅输出命令的正常结果；日志与错误一律写 stderr。
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return ExitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usageText)
		return ExitOK
	case "init":
		return runInit(args[1:], stdin, stdout, stderr)
	case "sync":
		return runSync(args[1:], stdout, stderr)
	case "serve":
		return runServe(args[1:], stdin, stdout, stderr)
	case "status":
		return runStatus(args[1:], stdout, stderr)
	case "rollback":
		return runRollback(args[1:], stdout, stderr)
	case "version":
		return runVersion(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "mirage: 未知子命令 %q\n\n", args[0])
		fmt.Fprint(stderr, usageText)
		return ExitUsage
	}
}
