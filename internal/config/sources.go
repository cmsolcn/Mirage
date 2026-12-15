package config

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/cmsolcn/mirage/internal/model"
	"github.com/cmsolcn/mirage/internal/subconv"
	"github.com/cmsolcn/mirage/internal/version"
)

// LoadSources 严格解析 sources.yaml，应用默认值并校验。
func LoadSources(path string) (*model.Sources, []string, error) {
	cfg := model.DefaultSources()
	if err := decodeStrict(path, &cfg); err != nil {
		return nil, nil, err
	}
	warns, err := validateSources(&cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	return &cfg, warns, nil
}

// validateSources 校验 sources.yaml 语义并回填由 panel_url/sub_id 合成的订阅地址。
//
// 错误信息不得回显完整 URI/凭据：source.url 为节点 URI 时只报告协议与字段名，
// source.nodes 只报告索引/协议/字段名；URL 解析类错误也不再带原始值。
func validateSources(s *model.Sources) ([]string, error) {
	var warns []string

	if s.Version != 1 {
		return nil, fmt.Errorf("version 必须为 1（当前为 %d）", s.Version)
	}
	if s.Source.Type != "subscription" {
		return nil, fmt.Errorf("source.type 只支持 %q（当前为 %q）", "subscription", s.Source.Type)
	}
	if s.Source.Retries < 0 {
		return nil, fmt.Errorf("source.retries 不能为负数（当前为 %d）", s.Source.Retries)
	}

	// panel_url/sub_id：仅在未提供 source.url 时合成；与 source.url 同时存在时以 url 为准。
	panelURL := strings.TrimSpace(s.Source.PanelURL)
	subID := strings.TrimSpace(s.Source.SubID)
	rawURL := strings.TrimSpace(s.Source.URL)
	if rawURL == "" && panelURL != "" && subID != "" {
		if _, err := validateSourceURL("source.panel_url", panelURL, s.Source.AllowInsecureHTTP); err != nil {
			return nil, err
		}
		rawURL = strings.TrimRight(panelURL, "/") + "/mihomo/" + url.PathEscape(subID)
	} else if rawURL != "" && (panelURL != "" || subID != "") {
		warns = append(warns, "source.url 与 source.panel_url/sub_id 同时存在，以 source.url 为准")
	} else if rawURL == "" && (panelURL != "" || subID != "") && len(s.Source.Nodes) > 0 {
		warns = append(warns, "source.panel_url 与 source.sub_id 未同时提供，已忽略（仅使用 source.nodes）")
	}

	if rawURL != "" {
		scheme := rawURIScheme(rawURL)
		switch {
		case subconv.IsNodeURI(rawURL):
			// source.url 直接是节点 URI：跳过 HTTP 拉取；错误只回显协议/字段名。
			if err := subconv.ValidateNodeURI(rawURL); err != nil {
				return nil, fmt.Errorf("source.url: %v", err)
			}
			if len(s.Source.Nodes)+1 > subconv.MaxNodes {
				return nil, fmt.Errorf("source.url 与 source.nodes 合计超过 %d 个节点", subconv.MaxNodes)
			}
			s.Source.URL = rawURL
		case scheme != "" && scheme != "http" && scheme != "https":
			// 未知协议只报 scheme，绝不回显 URI 其余部分（可能含凭据）。
			return nil, fmt.Errorf("source.url 只支持 https（或显式允许的 http）订阅地址或节点 URI（当前 scheme 为 %q）", scheme)
		default:
			if _, err := validateSourceURL("source.url", rawURL, s.Source.AllowInsecureHTTP); err != nil {
				return nil, err
			}
			s.Source.URL = rawURL
		}
	} else {
		s.Source.URL = ""
	}

	if len(s.Source.Nodes) > subconv.MaxNodes {
		return nil, fmt.Errorf("source.nodes 超过 %d 个节点上限", subconv.MaxNodes)
	}
	for i, raw := range s.Source.Nodes {
		node := strings.TrimSpace(raw)
		if node == "" {
			return nil, fmt.Errorf("source.nodes[%d] 不能为空", i)
		}
		if err := subconv.ValidateNodeURI(node); err != nil {
			return nil, fmt.Errorf("source.nodes[%d]: %v", i, err)
		}
		s.Source.Nodes[i] = node
	}

	if s.Source.URL == "" && len(s.Source.Nodes) == 0 {
		return nil, fmt.Errorf("必须提供 source.url 或 source.nodes，或同时提供 source.panel_url 与 source.sub_id")
	}

	if raw := strings.TrimSpace(s.Source.ExtraProxiesFile); raw != "" {
		if !filepath.IsAbs(raw) {
			return nil, fmt.Errorf("source.extra_proxies_file 必须是绝对路径")
		}
		s.Source.ExtraProxiesFile = raw
	} else {
		s.Source.ExtraProxiesFile = ""
	}

	if s.Source.UserAgent == "" {
		s.Source.UserAgent = "mirage/" + version.Version
	}

	if s.Mihomo.Binary == "" {
		return nil, fmt.Errorf("mihomo.binary 不能为空")
	}
	if strings.ContainsRune(s.Mihomo.Binary, '/') && !filepath.IsAbs(s.Mihomo.Binary) {
		return nil, fmt.Errorf("mihomo.binary 含路径分隔符但不是绝对路径（当前为 %q）", s.Mihomo.Binary)
	}
	if !filepath.IsAbs(s.Mihomo.ConfigPath) {
		return nil, fmt.Errorf("mihomo.config_path 必须是绝对路径（当前为 %q）", s.Mihomo.ConfigPath)
	}
	if !filepath.IsAbs(s.State.Dir) {
		return nil, fmt.Errorf("state.dir 必须是绝对路径（当前为 %q）", s.State.Dir)
	}

	switch s.Reload.Mode {
	case "controller", "none":
	default:
		return nil, fmt.Errorf("reload.mode 只支持 %q 或 %q（当前为 %q）", "controller", "none", s.Reload.Mode)
	}

	if s.Reload.Probe.Connectivity.Enabled {
		if _, err := validateSourceURL("reload.probe.connectivity.url", s.Reload.Probe.Connectivity.URL, true); err != nil {
			return nil, err
		}
	}

	return warns, nil
}

// rawURIScheme 提取 "scheme://" 前缀（小写）；无合法 scheme 时返回空串。
func rawURIScheme(raw string) string {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return ""
	}
	scheme := raw[:idx]
	for i, r := range scheme {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case i > 0 && (r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.'):
		default:
			return ""
		}
	}
	return strings.ToLower(scheme)
}

// validateSourceURL 校验订阅类 URL：默认只允许 https；http 仅允许回环地址或显式允许。
// 错误信息不回显原始 URL（可能含 sub-id/userinfo）。
func validateSourceURL(name, raw string, allowInsecureHTTP bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Scheme == "" {
		return nil, fmt.Errorf("%s 不是合法 URL（缺少合法 scheme 或主机）", name)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%s 不允许包含用户信息（userinfo）", name)
	}
	switch u.Scheme {
	case "https":
		// 允许。
	case "http":
		if !allowInsecureHTTP && !isLoopbackHost(u.Hostname()) {
			return nil, fmt.Errorf("%s 使用明文 http 且主机不是回环地址；确需使用请设置 source.allow_insecure_http: true", name)
		}
	default:
		return nil, fmt.Errorf("%s 只支持 https（或显式允许的 http），当前 scheme 为 %q", name, u.Scheme)
	}
	return u, nil
}

// isLoopbackHost 判断主机名是否为回环地址。
func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
