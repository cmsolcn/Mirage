package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/cmsolcn/mirage/internal/config"
	"github.com/cmsolcn/mirage/internal/version"
)

// ErrExists 表示初始化目标目录已存在输入文件且未指定 --force。
var ErrExists = errors.New("输入文件已存在")

// InitOptions 是 `mirage init` 的输入参数。
type InitOptions struct {
	Dir      string // 输入配置目录（sources.yaml 所在目录）
	URL      string // 直接给出订阅 URL
	PanelURL string // 或给出面板地址与 sub-id
	SubID    string
	Mihomo   string // mihomo 二进制路径，默认 "mihomo"
	Force    bool   // 覆盖已存在的输入文件
}

// InitResult 是初始化结果。
type InitResult struct {
	Dir      string
	Files    []string // 已写入的文件路径
	URL      string   // 生效的订阅 URL（已脱敏前的原始值，便于用户核对）
	Warnings []string
}

// initFileOrder 决定模板写入顺序与存在性检查顺序。
var initFileOrder = []string{"sources.yaml", "overlay.yaml", "patches.yaml"}

// Init 生成三份输入配置模板。模板会先用严格加载器自检，再写入目标目录：
// 目录 0700、文件 0600；目标文件已存在且未 Force 时返回 ErrExists（不覆盖）。
func Init(opts InitOptions) (*InitResult, error) {
	if opts.Dir == "" {
		return nil, fmt.Errorf("%w: 未指定输入目录", ErrConfig)
	}
	rawURL, err := initSubscriptionURL(opts)
	if err != nil {
		return nil, err
	}
	if opts.Mihomo == "" {
		opts.Mihomo = "mihomo"
	}
	secret, err := randomSecret()
	if err != nil {
		return nil, fmt.Errorf("%w: 生成 controller secret: %v", ErrIO, err)
	}

	files := map[string][]byte{
		"sources.yaml": []byte(fmt.Sprintf(sourcesTemplate, rawURL, version.Version, opts.Mihomo)),
		"overlay.yaml": []byte(fmt.Sprintf(overlayTemplate, secret)),
		"patches.yaml": []byte(patchesTemplate),
	}

	// 用临时目录 + 与运行时相同的严格加载器校验模板，避免写入不可用配置。
	tmpDir, err := os.MkdirTemp("", "mirage-init-*")
	if err != nil {
		return nil, fmt.Errorf("%w: 创建临时目录: %v", ErrIO, err)
	}
	defer os.RemoveAll(tmpDir)
	for _, name := range initFileOrder {
		if err := os.WriteFile(filepath.Join(tmpDir, name), files[name], 0o600); err != nil {
			return nil, fmt.Errorf("%w: 写入临时模板: %v", ErrIO, err)
		}
	}
	_, warns, err := config.LoadAll(tmpDir)
	if err != nil {
		return nil, fmt.Errorf("%w: 生成的模板未通过校验: %v", ErrConfig, err)
	}

	if !opts.Force {
		var existing []string
		for _, name := range initFileOrder {
			if _, err := os.Stat(filepath.Join(opts.Dir, name)); err == nil {
				existing = append(existing, name)
			}
		}
		if len(existing) > 0 {
			return nil, fmt.Errorf("%w: %s 已存在（如需覆盖请加 --force）", ErrExists, strings.Join(existing, "、"))
		}
	}

	if err := os.MkdirAll(opts.Dir, 0o700); err != nil {
		return nil, fmt.Errorf("%w: 创建目录 %s: %v", ErrIO, opts.Dir, err)
	}
	created := make([]string, 0, len(initFileOrder))
	for _, name := range initFileOrder {
		path := filepath.Join(opts.Dir, name)
		if err := os.WriteFile(path, files[name], 0o600); err != nil {
			return nil, fmt.Errorf("%w: 写入 %s: %v", ErrIO, path, err)
		}
		created = append(created, path)
	}
	return &InitResult{Dir: opts.Dir, Files: created, URL: rawURL, Warnings: warns}, nil
}

// initSubscriptionURL 解析 --url 或 --panel-url + --sub-id，与 config 的合成规则保持一致。
func initSubscriptionURL(opts InitOptions) (string, error) {
	if opts.URL != "" {
		return opts.URL, nil
	}
	if opts.PanelURL != "" && opts.SubID != "" {
		return strings.TrimRight(opts.PanelURL, "/") + "/mihomo/" + url.PathEscape(opts.SubID), nil
	}
	if opts.PanelURL != "" || opts.SubID != "" {
		return "", fmt.Errorf("%w: --panel-url 与 --sub-id 必须同时提供", ErrConfig)
	}
	return "", fmt.Errorf("%w: 需要 --url，或同时提供 --panel-url 与 --sub-id", ErrConfig)
}

// randomSecret 生成 32 位十六进制 controller secret（16 字节随机数）。
func randomSecret() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

const sourcesTemplate = `# Mirage 输入配置：订阅来源与运行时设置（严格解析，未知字段报错）。
# 权限建议 root:root 0600；不要提交到版本库。
#
# source.url 支持两类来源：
#   1) http(s) 订阅地址：返回 Clash YAML、Xray/V2Ray base64 或明文节点 URI 列表均可；
#   2) 单个节点 URI：vless://、ss://、vmess://、trojan://、hysteria2://、hy2://、tuic://、socks5://，
#      此时跳过 HTTP 拉取（例如 mirage init --url 'vless://...'）。
# 可选 source.nodes 为节点 URI 列表，会与 url 拉取的节点合并追加；无 url 时可单独使用：
# nodes:
#   - "vless://00000000-0000-0000-0000-000000000000@node.example.com:443?security=tls&sni=node.example.com#node-1"
version: 1

source:
  type: subscription
  url: %q
  timeout: 20s
  retries: 2
  user_agent: "mirage/%s"
  allow_insecure_http: false

mihomo:
  binary: %q
  config_path: "/etc/mihomo/config.yaml"
  group: "mihomo"

validate:
  timeout: 10s

reload:
  mode: controller
  timeout: 10s
  probe:
    controller: true
    connectivity:
      enabled: false
      url: "http://www.gstatic.com/generate_204"
      timeout: 8s

state:
  dir: "/var/lib/mirage"
`

const overlayTemplate = `# Mirage overlay：map 深合并、数组整体替换进订阅 base。
# 指令键：prepend-rules / append-rules / prepend-proxies / append-proxies /
#         prepend-proxy-groups / append-proxy-groups
# 注意：不要在这里写 proxies 或 proxy-providers（会被拒绝，请用补丁或指令）。
mixed-port: 7890
allow-lan: false
bind-address: "*"
ipv6: false
mode: rule
log-level: warning
external-controller: 127.0.0.1:9090
secret: %q
unified-delay: true
tcp-concurrent: true

tun:
  enable: true
  stack: system
  auto-route: true
  auto-detect-interface: true
  dns-hijack:
    - "any:53"

dns:
  enable: true
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/16
  nameserver:
    - "https://1.1.1.1/dns-query"
    - "223.5.5.5"

proxy-groups:
  - name: PROXY
    type: select
    proxies:
      - 自动
      - DIRECT
      - "*"
  - name: 自动
    type: url-test
    url: "http://www.gstatic.com/generate_204"
    interval: 300
    tolerance: 50
    proxies: []

rules:
  - GEOIP,CN,DIRECT
  - MATCH,PROXY
`

const patchesTemplate = `# Mirage 节点补丁（纯函数引擎，可选）。
# 默认留空：3x-ui 输出已包含 Reality 四字段（POC-2 实测）。
# 若面板缺失字段，可添加：
#   version: 1
#   patches:
#     - name: 补齐 Reality 字段
#       match:
#         type: vless
#         tls: true
#       set:
#         flow: xtls-rprx-vision
#         reality-opts.support-x25519mlkem768: true
#       delete: ["flow"]
version: 1
patches: []
`
