// Command mirage 是 Mirage 的唯一入口：把 3x-ui 订阅安全地同步成本机 mihomo 配置。
package main

import (
	"os"

	"github.com/cmsolcn/mirage/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
