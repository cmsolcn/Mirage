package cli

import (
	"flag"

	"github.com/cmsolcn/mirage/internal/app"
)

// commonFlags 是各子命令共享的路径与日志选项。
type commonFlags struct {
	dir        string
	configPath string
	stateDir   string
	mihomo     string
	verbose    bool
}

// bind 把通用选项注册到 fs。
func (c *commonFlags) bind(fs *flag.FlagSet) {
	fs.StringVar(&c.dir, "dir", "/etc/mirage", "输入配置目录（sources.yaml 所在目录）")
	fs.StringVar(&c.configPath, "config", "", "live config 路径（默认取 sources.yaml 的 mihomo.config_path）")
	fs.StringVar(&c.stateDir, "state-dir", "", "状态目录（默认取 sources.yaml 的 state.dir）")
	fs.StringVar(&c.mihomo, "mihomo", "", "mihomo 二进制（默认取 sources.yaml 的 mihomo.binary）")
	fs.BoolVar(&c.verbose, "verbose", false, "输出 debug 日志")
}

// options 转换为 app.Options。
func (c *commonFlags) options() app.Options {
	return app.Options{
		Dir:          c.dir,
		ConfigPath:   c.configPath,
		StateDir:     c.stateDir,
		MihomoBinary: c.mihomo,
	}
}
