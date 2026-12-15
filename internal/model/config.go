package model

import (
	"errors"
	"fmt"
	"time"

	"gopkg.in/yaml.v3"
)

// Sources 是 sources.yaml 的严格解析结果。
type Sources struct {
	Version  int      `yaml:"version"`
	Source   Source   `yaml:"source"`
	Mihomo   Mihomo   `yaml:"mihomo"`
	Validate Validate `yaml:"validate"`
	Reload   Reload   `yaml:"reload"`
	State    State    `yaml:"state"`
}

// Source 描述订阅来源及拉取参数。
//
// URL 可以是 http(s) 订阅地址（拉取后自动识别 Clash YAML / base64 / 明文 URI 列表），
// 也可以是单个节点 URI（vless/ss/vmess/trojan/hysteria2/hy2/tuic/socks5，跳过 HTTP 拉取）。
// Nodes 为可选的附加节点 URI 列表，与 URL 拉取的节点合并追加；无 URL 时可单独使用。
type Source struct {
	Type              string      `yaml:"type"`
	URL               string      `yaml:"url"`
	PanelURL          string      `yaml:"panel_url"`
	SubID             string      `yaml:"sub_id"`
	Nodes             NodeURIList `yaml:"nodes"`
	ExtraProxiesFile  string      `yaml:"extra_proxies_file"`
	Timeout           Duration    `yaml:"timeout"`
	Retries           int         `yaml:"retries"`
	UserAgent         string      `yaml:"user_agent"`
	AllowInsecureHTTP bool        `yaml:"allow_insecure_http"`
}

// NodeURIList 是 source.nodes 的节点 URI 列表。
//
// 自定义 UnmarshalYAML 避免 yaml.v3 在类型错误时把原始 URI 片段（可能含凭据）
// 写进错误信息：只报告“第 N 项必须是字符串”等安全文案。
type NodeURIList []string

// UnmarshalYAML 严格解码字符串列表，错误文本不携带任何字段值。
func (l *NodeURIList) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.SequenceNode {
		return errors.New("source.nodes 必须是节点 URI 字符串列表")
	}
	out := make([]string, 0, len(value.Content))
	for i, item := range value.Content {
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
			return fmt.Errorf("source.nodes 第 %d 项必须是字符串", i+1)
		}
		out = append(out, item.Value)
	}
	*l = out
	return nil
}

// Mihomo 描述 mihomo 二进制与 live 配置路径。
type Mihomo struct {
	Binary     string `yaml:"binary"`
	ConfigPath string `yaml:"config_path"`
	Group      string `yaml:"group"`
}

// Validate 描述内核校验参数。
type Validate struct {
	Timeout Duration `yaml:"timeout"`
}

// Reload 描述配置下发（重载）参数。
type Reload struct {
	Mode    string   `yaml:"mode"`
	Timeout Duration `yaml:"timeout"`
	Probe   Probe    `yaml:"probe"`
}

// Probe 描述重载后的探测项。
type Probe struct {
	Controller   bool         `yaml:"controller"`
	Connectivity Connectivity `yaml:"connectivity"`
}

// Connectivity 描述可选的连通性探测。
type Connectivity struct {
	Enabled bool     `yaml:"enabled"`
	URL     string   `yaml:"url"`
	Timeout Duration `yaml:"timeout"`
}

// State 描述状态目录。
type State struct {
	Dir string `yaml:"dir"`
}

// DefaultSources 返回应用了文档默认值、尚未解码文件的 Sources。
// 解码器只会覆盖文件中出现的字段，因此未出现的键保持这里的默认值。
// 注意 Version 不设默认值：必须由用户显式写 version: 1。
func DefaultSources() Sources {
	return Sources{
		Source: Source{
			Type:    "subscription",
			Timeout: Duration(20 * time.Second),
			Retries: 2,
		},
		Mihomo: Mihomo{
			Binary:     "mihomo",
			ConfigPath: "/etc/mihomo/config.yaml",
			Group:      "mihomo",
		},
		Validate: Validate{Timeout: Duration(10 * time.Second)},
		Reload: Reload{
			Mode:    "controller",
			Timeout: Duration(10 * time.Second),
			Probe: Probe{
				Controller: true,
				Connectivity: Connectivity{
					Enabled: false,
					URL:     "http://www.gstatic.com/generate_204",
					Timeout: Duration(8 * time.Second),
				},
			},
		},
		State: State{Dir: "/var/lib/mirage"},
	}
}
