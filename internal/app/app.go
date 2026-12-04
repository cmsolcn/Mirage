// Package app 编排 Mirage 的主流水线。
//
// M1 阶段只提供输入加载与环境检查；M2 起在此接入 fetch/merge/validate/deploy/state。
package app

import (
	"errors"
	"fmt"
	"os"

	"github.com/cmsolcn/mirage/internal/config"
)

// ErrNotExist 表示输入路径不存在或不是目录（CLI 映射为退出码 71）。
var ErrNotExist = errors.New("路径不存在")

// Options 是各子命令共享的输入路径选项；空字符串表示"使用 sources.yaml 中的值"。
type Options struct {
	Dir          string
	ConfigPath   string
	StateDir     string
	MihomoBinary string
}

// LoadInputs 检查配置目录并读取三个输入文件，返回加载结果与需要提醒用户的警告。
func LoadInputs(opts Options) (*config.Set, []string, error) {
	if opts.Dir == "" {
		return nil, nil, fmt.Errorf("%w: 配置目录未指定", ErrNotExist)
	}
	info, err := os.Stat(opts.Dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("%w: 配置目录 %s", ErrNotExist, opts.Dir)
		}
		return nil, nil, fmt.Errorf("检查配置目录 %s: %w", opts.Dir, err)
	}
	if !info.IsDir() {
		return nil, nil, fmt.Errorf("%w: %s 不是目录", ErrNotExist, opts.Dir)
	}

	set, warns, err := config.LoadAll(opts.Dir)
	if err != nil {
		return nil, nil, err
	}

	// 命令行显式选项优先于 sources.yaml。
	if opts.ConfigPath != "" {
		set.Sources.Mihomo.ConfigPath = opts.ConfigPath
	}
	if opts.StateDir != "" {
		set.Sources.State.Dir = opts.StateDir
	}
	if opts.MihomoBinary != "" {
		set.Sources.Mihomo.Binary = opts.MihomoBinary
	}
	return set, warns, nil
}
