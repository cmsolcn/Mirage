package config

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/cmsolcn/mirage/internal/model"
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

	switch {
	case s.Source.URL != "":
		if s.Source.PanelURL != "" || s.Source.SubID != "" {
			warns = append(warns, "source.url 与 source.panel_url/sub_id 同时存在，以 source.url 为准")
		}
		if _, err := validateSourceURL("source.url", s.Source.URL, s.Source.AllowInsecureHTTP); err != nil {
			return nil, err
		}
	case s.Source.PanelURL != "" && s.Source.SubID != "":
		if _, err := validateSourceURL("source.panel_url", s.Source.PanelURL, s.Source.AllowInsecureHTTP); err != nil {
			return nil, err
		}
		s.Source.URL = strings.TrimRight(s.Source.PanelURL, "/") + "/mihomo/" + url.PathEscape(s.Source.SubID)
	default:
		return nil, fmt.Errorf("必须提供 source.url，或同时提供 source.panel_url 与 source.sub_id")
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

// validateSourceURL 校验订阅类 URL：默认只允许 https；http 仅允许回环地址或显式允许。
func validateSourceURL(name, raw string, allowInsecureHTTP bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("%s 不是合法 URL: %q", name, raw)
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
