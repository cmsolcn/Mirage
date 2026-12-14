// Package panelcfg 解析 `mirage serve` 的 panel.yaml（严格模式，design D12/§16.2）。
package panelcfg

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/model"
)

// DefaultPath 是面板配置的默认路径。
const DefaultPath = "/etc/mirage/panel.yaml"

// Config 是 panel.yaml 的根结构。
type Config struct {
	// Listen 是面板监听地址，默认只监听本机（design D12）。
	Listen string `yaml:"listen"`
	// Title 是面板标题。
	Title string `yaml:"title"`
	// Core 描述要连接的内核。
	Core Core `yaml:"core"`
}

// Core 是内核连接配置。
type Core struct {
	// Kind 为 mock / mihomo / xray（xray 在 P4 提供）。
	Kind string `yaml:"kind"`
	// Controller 是内核控制接口地址（mihomo: http://127.0.0.1:9091）。
	Controller string `yaml:"controller"`
	// Secret 是 controller 的 Bearer secret。
	Secret string `yaml:"secret"`
	// Timeout 是单次请求超时。
	Timeout model.Duration `yaml:"timeout"`
}

// Default 返回默认配置。
func Default() Config {
	return Config{
		Listen: "127.0.0.1:8081",
		Title:  "Mirage",
		Core: Core{
			Kind:    "mock",
			Timeout: model.Duration(0),
		},
	}
}

// Load 读取并校验 panel.yaml；文件不存在时返回默认配置。
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("读取面板配置 %s: %w", path, err)
	}
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("解析面板配置 %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("面板配置 %s: %w", path, err)
	}
	return cfg, nil
}

// Validate 校验配置并补默认值。
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Listen) == "" {
		c.Listen = Default().Listen
	}
	if strings.TrimSpace(c.Title) == "" {
		c.Title = Default().Title
	}
	c.Core.Kind = strings.ToLower(strings.TrimSpace(c.Core.Kind))
	switch c.Core.Kind {
	case "mock":
		return nil
	case "mihomo":
		if strings.TrimSpace(c.Core.Controller) == "" {
			return fmt.Errorf("core.kind=mihomo 时必须提供 core.controller")
		}
		u, err := url.Parse(c.Core.Controller)
		if err != nil || u.Host == "" {
			return fmt.Errorf("core.controller 不是合法 URL")
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("core.controller 仅支持 http/https")
		}
	case "xray":
		return fmt.Errorf("core.kind=xray 将在 P4 提供")
	default:
		return fmt.Errorf("不支持的 core.kind %q（可选 mock/mihomo）", c.Core.Kind)
	}
	return nil
}

// TimeoutOr 返回配置的超时，0 时使用 fallback。
func (c Core) TimeoutOr(fallback model.Duration) model.Duration {
	if c.Timeout <= 0 {
		return fallback
	}
	return c.Timeout
}
