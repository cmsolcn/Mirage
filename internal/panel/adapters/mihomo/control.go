package mihomo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

// 控制操作默认超时与探测参数（P2）；与 mihomo API 文档一致。
const (
	controlTimeout     = 10 * time.Second
	delayTimeout       = 5 * time.Second
	delayProbeURL      = "http://www.gstatic.com/generate_204"
	minDelayTimeoutMS  = 1000
	maxDelayTimeoutMS  = 10000
	maxControlRespSize = 1 << 20
)

// logLevels 是 mihomo 支持的日志级别。
var logLevels = map[string]bool{
	"silent":  true,
	"error":   true,
	"warning": true,
	"info":    true,
	"debug":   true,
}

// doControl 执行一次写操作或需要精确状态码的控制请求。
func (a *Adapter) doControl(ctx context.Context, method, path string, body any, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("编码 mihomo 请求体: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if a.secret != "" {
		req.Header.Set("Authorization", "Bearer "+a.secret)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 mihomo %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxControlRespSize))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("mihomo %s %s 返回 HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}

// CloseConnection 实现 core.Controller。
func (a *Adapter) CloseConnection(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("连接 id 为空")
	}
	_, err := a.doControl(ctx, http.MethodDelete, "/connections/"+url.PathEscape(id), nil, controlTimeout)
	return err
}

// CloseAllConnections 实现 core.Controller。
func (a *Adapter) CloseAllConnections(ctx context.Context) error {
	_, err := a.doControl(ctx, http.MethodDelete, "/connections", nil, controlTimeout)
	return err
}

// SelectProxy 实现 core.Controller。
func (a *Adapter) SelectProxy(ctx context.Context, group, name string) error {
	if strings.TrimSpace(group) == "" || strings.TrimSpace(name) == "" {
		return fmt.Errorf("分组名与节点名不能为空")
	}
	body := map[string]string{"name": name}
	_, err := a.doControl(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), body, controlTimeout)
	return err
}

// TestDelay 实现 core.Controller。
func (a *Adapter) TestDelay(ctx context.Context, proxy, probeURL string, timeout time.Duration) (int, error) {
	if strings.TrimSpace(proxy) == "" {
		return 0, fmt.Errorf("节点名不能为空")
	}
	if probeURL == "" {
		probeURL = delayProbeURL
	}
	timeoutMS := int(timeout / time.Millisecond)
	if timeoutMS <= 0 {
		timeoutMS = int(delayTimeout / time.Millisecond)
	}
	if timeoutMS < minDelayTimeoutMS {
		timeoutMS = minDelayTimeoutMS
	}
	if timeoutMS > maxDelayTimeoutMS {
		timeoutMS = maxDelayTimeoutMS
	}
	query := url.Values{}
	query.Set("url", probeURL)
	query.Set("timeout", strconv.Itoa(timeoutMS))
	data, err := a.doControl(ctx, http.MethodGet,
		"/proxies/"+url.PathEscape(proxy)+"/delay?"+query.Encode(), nil, delayTimeout+time.Duration(timeoutMS)*time.Millisecond)
	if err != nil {
		return 0, err
	}
	var resp struct {
		Delay int `json:"delay"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return 0, fmt.Errorf("解析 mihomo 延迟响应: %w", err)
	}
	return resp.Delay, nil
}

// UpdateProvider 实现 core.Controller。
func (a *Adapter) UpdateProvider(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("provider 名不能为空")
	}
	_, err := a.doControl(ctx, http.MethodPut, "/providers/proxies/"+url.PathEscape(name), nil, controlTimeout)
	return err
}

// HealthCheckProvider 实现 core.Controller。
func (a *Adapter) HealthCheckProvider(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("provider 名不能为空")
	}
	_, err := a.doControl(ctx, http.MethodGet, "/providers/proxies/"+url.PathEscape(name)+"/healthcheck", nil, controlTimeout)
	return err
}

// SetRulesDisabled 实现 core.Controller。
func (a *Adapter) SetRulesDisabled(ctx context.Context, disabled map[int]bool) error {
	if len(disabled) == 0 {
		return fmt.Errorf("禁用规则集合为空")
	}
	body := make(map[string]bool, len(disabled))
	for idx, off := range disabled {
		if idx < 0 {
			return fmt.Errorf("规则下标不能为负: %d", idx)
		}
		body[strconv.Itoa(idx)] = off
	}
	_, err := a.doControl(ctx, http.MethodPatch, "/rules/disable", body, controlTimeout)
	return err
}

// SetLogLevel 实现 core.Controller。
func (a *Adapter) SetLogLevel(ctx context.Context, level string) error {
	level = strings.ToLower(strings.TrimSpace(level))
	if !logLevels[level] {
		return fmt.Errorf("不支持的日志级别 %q（可选 silent/error/warning/info/debug）", level)
	}
	_, err := a.doControl(ctx, http.MethodPatch, "/configs", map[string]string{"log-level": level}, controlTimeout)
	return err
}

// Providers 实现 core.ProviderReader。
func (a *Adapter) Providers(ctx context.Context) ([]core.Provider, error) {
	var resp struct {
		Providers map[string]struct {
			Name        string `json:"name"`
			Type        string `json:"type"`
			VehicleType string `json:"vehicleType"`
			UpdatedAt   string `json:"updatedAt"`
			Proxies     []struct {
				Name string `json:"name"`
			} `json:"proxies"`
		} `json:"providers"`
	}
	if err := a.doJSON(ctx, "/providers/proxies", controlTimeout, &resp); err != nil {
		return nil, err
	}
	out := make([]core.Provider, 0, len(resp.Providers))
	for key, p := range resp.Providers {
		name := p.Name
		if name == "" {
			name = key
		}
		out = append(out, core.Provider{
			Name:        name,
			Type:        p.Type,
			VehicleType: p.VehicleType,
			UpdatedAt:   p.UpdatedAt,
			ProxyCount:  len(p.Proxies),
		})
	}
	// 稳定输出：按名称排序。
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Name < out[j-1].Name; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// ProviderDetail 实现 core.ProviderDetailReader：读取单个代理 provider 详情。
func (a *Adapter) ProviderDetail(ctx context.Context, name string) (*core.ProviderDetail, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("provider 名称不能为空")
	}
	var resp struct {
		Name        string `json:"name"`
		Type        string `json:"type"`
		VehicleType string `json:"vehicleType"`
		TestURL     string `json:"testUrl"`
		UpdatedAt   string `json:"updatedAt"`
		Proxies     []struct {
			Name    string `json:"name"`
			Type    string `json:"type"`
			Alive   bool   `json:"alive"`
			Delay   int    `json:"delay"`
			History []struct {
				Time  string `json:"time"`
				Delay int    `json:"delay"`
			} `json:"history"`
		} `json:"proxies"`
	}
	if err := a.doJSON(ctx, "/providers/proxies/"+url.PathEscape(name), controlTimeout, &resp); err != nil {
		return nil, err
	}
	detail := &core.ProviderDetail{
		Name:        resp.Name,
		Type:        resp.Type,
		VehicleType: resp.VehicleType,
		TestURL:     resp.TestURL,
		UpdatedAt:   resp.UpdatedAt,
	}
	if detail.Name == "" {
		detail.Name = name
	}
	detail.Proxies = make([]core.ProviderProxy, 0, len(resp.Proxies))
	for _, item := range resp.Proxies {
		proxy := core.ProviderProxy{Name: item.Name, Type: item.Type, Alive: item.Alive, Delay: item.Delay}
		for _, h := range item.History {
			point := core.DelayPoint{Delay: h.Delay}
			if ts, err := time.Parse(time.RFC3339, h.Time); err == nil {
				point.Time = ts
			}
			proxy.History = append(proxy.History, point)
		}
		detail.Proxies = append(detail.Proxies, proxy)
	}
	return detail, nil
}

// TestGroupDelay 实现 core.Controller：测试分组内全部节点延迟。
func (a *Adapter) TestGroupDelay(ctx context.Context, group, urlStr string, timeout time.Duration) (map[string]int, error) {
	if strings.TrimSpace(group) == "" {
		return nil, fmt.Errorf("分组名称为空")
	}
	if strings.TrimSpace(urlStr) == "" {
		urlStr = delayProbeURL
	}
	ms := int(timeout / time.Millisecond)
	if ms < minDelayTimeoutMS {
		ms = minDelayTimeoutMS
	}
	if ms > maxDelayTimeoutMS {
		ms = maxDelayTimeoutMS
	}
	path := "/group/" + url.PathEscape(group) + "/delay?url=" + url.QueryEscape(urlStr) + "&timeout=" + strconv.Itoa(ms)
	var resp map[string]int
	if err := a.doJSON(ctx, path, timeout+2*time.Second, &resp); err != nil {
		return nil, err
	}
	if resp == nil {
		resp = map[string]int{}
	}
	return resp, nil
}

// PatchConfig 实现 core.Controller：修改内核运行配置（不落盘，重启后恢复）。
func (a *Adapter) PatchConfig(ctx context.Context, patch map[string]any) error {
	if len(patch) == 0 {
		return fmt.Errorf("运行配置为空")
	}
	_, err := a.doControl(ctx, http.MethodPatch, "/configs", patch, controlTimeout)
	return err
}

// FlushFakeIP 实现 core.Controller：清空 fake-ip 缓存。
func (a *Adapter) FlushFakeIP(ctx context.Context) error {
	_, err := a.doControl(ctx, http.MethodPost, "/cache/fakeip/flush", nil, controlTimeout)
	return err
}

// FlushDNSCache 实现 core.Controller：清空 DNS 缓存。
func (a *Adapter) FlushDNSCache(ctx context.Context) error {
	_, err := a.doControl(ctx, http.MethodPost, "/cache/dns/flush", nil, controlTimeout)
	return err
}

// RuleProviders 实现 core.RuleProviderReader：列出规则 provider。
func (a *Adapter) RuleProviders(ctx context.Context) ([]core.RuleProvider, error) {
	var resp struct {
		Providers map[string]struct {
			Name        string `json:"name"`
			Type        string `json:"type"`
			VehicleType string `json:"vehicleType"`
			Behavior    string `json:"behavior"`
			Format      string `json:"format"`
			RuleCount   int    `json:"ruleCount"`
			UpdatedAt   string `json:"updatedAt"`
		} `json:"providers"`
	}
	if err := a.doJSON(ctx, "/providers/rules", controlTimeout, &resp); err != nil {
		return nil, err
	}
	out := make([]core.RuleProvider, 0, len(resp.Providers))
	for key, p := range resp.Providers {
		name := p.Name
		if name == "" {
			name = key
		}
		out = append(out, core.RuleProvider{
			Name:        name,
			Type:        p.Type,
			VehicleType: p.VehicleType,
			Behavior:    p.Behavior,
			Format:      p.Format,
			RuleCount:   p.RuleCount,
			UpdatedAt:   p.UpdatedAt,
		})
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Name < out[j-1].Name; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// UpdateRuleProvider 实现 core.Controller：触发规则 provider 更新。
func (a *Adapter) UpdateRuleProvider(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("规则 provider 名称为空")
	}
	_, err := a.doControl(ctx, http.MethodPut, "/providers/rules/"+url.PathEscape(name), nil, controlTimeout)
	return err
}

// 编译期断言：mihomo 适配器实现 P2 控制能力。
var (
	_ core.Controller         = (*Adapter)(nil)
	_ core.ProviderReader     = (*Adapter)(nil)
	_ core.RuleProviderReader = (*Adapter)(nil)
)
