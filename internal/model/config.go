package model

import "time"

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
type Source struct {
	Type              string   `yaml:"type"`
	URL               string   `yaml:"url"`
	PanelURL          string   `yaml:"panel_url"`
	SubID             string   `yaml:"sub_id"`
	Timeout           Duration `yaml:"timeout"`
	Retries           int      `yaml:"retries"`
	UserAgent         string   `yaml:"user_agent"`
	AllowInsecureHTTP bool     `yaml:"allow_insecure_http"`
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
