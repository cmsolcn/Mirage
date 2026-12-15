// Package mihomo 是 mihomo REST/流 API 的只读适配器（design D16/§16.6，P1 起使用）。
//
// 只读：P0/P1 不通过本适配器写任何配置；配置下发走 internal/app 的安全流水线（D15）。
package mihomo

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

// Options 是适配器配置。
type Options struct {
	// Controller 形如 http://127.0.0.1:9091。
	Controller string
	// Secret 是 controller Bearer secret。
	Secret string
	// Timeout 是普通请求超时；流式请求不受此限制。
	Timeout time.Duration
}

// Adapter 实现 core.Core。
type Adapter struct {
	base      string
	secret    string
	client    *http.Client
	startedAt time.Time
}

// New 创建适配器。
func New(opts Options) (*Adapter, error) {
	base := strings.TrimRight(strings.TrimSpace(opts.Controller), "/")
	if base == "" {
		return nil, fmt.Errorf("mihomo controller 地址为空")
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 10 * time.Second
	}
	return &Adapter{
		base:      base,
		secret:    opts.Secret,
		startedAt: time.Now(),
		client: &http.Client{Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ResponseHeaderTimeout: opts.Timeout,
			IdleConnTimeout:       90 * time.Second,
			MaxIdleConnsPerHost:   4,
		}},
	}, nil
}

// Kind 实现 core.Core。
func (a *Adapter) Kind() string { return "mihomo" }

// Close 实现 core.Core。
func (a *Adapter) Close() error {
	a.client.CloseIdleConnections()
	return nil
}

func (a *Adapter) newRequest(ctx context.Context, path string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if a.secret != "" {
		req.Header.Set("Authorization", "Bearer "+a.secret)
	}
	return req, nil
}

// doJSON 执行一次普通 GET 并解码 JSON。
func (a *Adapter) doJSON(ctx context.Context, path string, timeout time.Duration, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := a.newRequest(ctx, path)
	if err != nil {
		return err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("请求 mihomo %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("mihomo %s 返回 HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(out); err != nil {
		return fmt.Errorf("解析 mihomo %s 响应: %w", path, err)
	}
	return nil
}

// Meta 实现 core.Core。
func (a *Adapter) Meta(ctx context.Context) (core.Meta, error) {
	var v struct {
		Version string `json:"version"`
	}
	if err := a.doJSON(ctx, "/version", 5*time.Second, &v); err != nil {
		return core.Meta{}, err
	}
	// mihomo /version 不返回启动时间：以适配器建立时间近似（面板运行时长展示用）。
	return core.Meta{Kind: "mihomo", Version: v.Version, StartedAt: a.startedAt}, nil
}

type connectionsResponse struct {
	DownloadTotal int64 `json:"downloadTotal"`
	UploadTotal   int64 `json:"uploadTotal"`
	Memory        int64 `json:"memory"`
	Connections   []struct {
		ID       string `json:"id"`
		Metadata struct {
			Network         string `json:"network"`
			Type            string `json:"type"`
			SourceIP        string `json:"sourceIP"`
			DestinationIP   string `json:"destinationIP"`
			SourcePort      string `json:"sourcePort"`
			DestinationPort string `json:"destinationPort"`
			InboundName     string `json:"inboundName"`
			Host            string `json:"host"`
			SniffHost       string `json:"sniffHost"`
			ProcessPath     string `json:"processPath"`
		} `json:"metadata"`
		Upload      int64     `json:"upload"`
		Download    int64     `json:"download"`
		Start       time.Time `json:"start"`
		Chains      []string  `json:"chains"`
		Rule        string    `json:"rule"`
		RulePayload string    `json:"rulePayload"`
	} `json:"connections"`
}

func (r *connectionsResponse) toCore() ([]core.Connection, int64, int64, int64) {
	out := make([]core.Connection, 0, len(r.Connections))
	for _, c := range r.Connections {
		out = append(out, core.Connection{
			ID:              c.ID,
			Start:           c.Start,
			Host:            c.Metadata.Host,
			Network:         c.Metadata.Network,
			Type:            c.Metadata.Type,
			Rule:            c.Rule,
			RulePayload:     c.RulePayload,
			Chains:          c.Chains,
			SourceIP:        c.Metadata.SourceIP,
			SourcePort:      c.Metadata.SourcePort,
			DestinationIP:   c.Metadata.DestinationIP,
			DestinationPort: c.Metadata.DestinationPort,
			InboundName:     c.Metadata.InboundName,
			Process:         c.Metadata.ProcessPath,
			SniffHost:       c.Metadata.SniffHost,
			Upload:          c.Upload,
			Download:        c.Download,
		})
	}
	return out, r.UploadTotal, r.DownloadTotal, r.Memory
}

// Connections 实现 core.Core。
func (a *Adapter) Connections(ctx context.Context) ([]core.Connection, error) {
	var r connectionsResponse
	if err := a.doJSON(ctx, "/connections", 10*time.Second, &r); err != nil {
		return nil, err
	}
	conns, _, _, _ := r.toCore()
	return conns, nil
}

// Overview 实现 core.Core。
func (a *Adapter) Overview(ctx context.Context) (core.Overview, error) {
	var version struct {
		Version string `json:"version"`
	}
	if err := a.doJSON(ctx, "/version", 5*time.Second, &version); err != nil {
		return core.Overview{}, err
	}
	var conns connectionsResponse
	if err := a.doJSON(ctx, "/connections", 10*time.Second, &conns); err != nil {
		return core.Overview{}, err
	}
	var cfg map[string]any
	_ = a.doJSON(ctx, "/configs", 5*time.Second, &cfg)
	mode, _ := cfg["mode"].(string)
	return core.Overview{
		Kind:        "mihomo",
		Version:     version.Version,
		Mode:        mode,
		UpTotal:     conns.UploadTotal,
		DownTotal:   conns.DownloadTotal,
		Connections: len(conns.Connections),
		MemoryInuse: conns.Memory,
	}, nil
}

type proxiesResponse struct {
	Proxies map[string]struct {
		Type    string   `json:"type"`
		Now     string   `json:"now"`
		Alive   bool     `json:"alive"`
		All     []string `json:"all"`
		History []struct {
			Time  time.Time `json:"time"`
			Delay int       `json:"delay"`
		} `json:"history"`
	} `json:"proxies"`
}

var groupTypes = map[string]string{
	"selector":    "select",
	"urltest":     "url-test",
	"fallback":    "fallback",
	"loadbalance": "load-balance",
	"relay":       "relay",
}

// Proxies 实现 core.Core。
func (a *Adapter) Proxies(ctx context.Context) ([]core.Proxy, error) {
	var r proxiesResponse
	if err := a.doJSON(ctx, "/proxies", 10*time.Second, &r); err != nil {
		return nil, err
	}
	out := make([]core.Proxy, 0, len(r.Proxies))
	for name, p := range r.Proxies {
		kind := strings.ToLower(p.Type)
		proxy := core.Proxy{Name: name, Type: kind, Now: p.Now, Alive: p.Alive}
		if g, ok := groupTypes[kind]; ok {
			proxy.Group = true
			proxy.Type = g
			proxy.All = append([]string(nil), p.All...)
		}
		for _, h := range p.History {
			proxy.History = append(proxy.History, core.DelayPoint{Time: h.Time, Delay: h.Delay})
		}
		if n := len(proxy.History); n > 0 {
			proxy.Delay = proxy.History[n-1].Delay
		}
		out = append(out, proxy)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Rules 实现 core.Core。
func (a *Adapter) Rules(ctx context.Context) ([]core.Rule, error) {
	var r struct {
		Rules []struct {
			Index   int    `json:"index"`
			Type    string `json:"type"`
			Payload string `json:"payload"`
			Proxy   string `json:"proxy"`
			Extra   struct {
				Disabled  bool   `json:"disabled"`
				HitCount  int64  `json:"hitCount"`
				HitAt     string `json:"hitAt"`
				MissCount int64  `json:"missCount"`
				MissAt    string `json:"missAt"`
			} `json:"extra"`
		} `json:"rules"`
	}
	if err := a.doJSON(ctx, "/rules", 10*time.Second, &r); err != nil {
		return nil, err
	}
	out := make([]core.Rule, 0, len(r.Rules))
	for i, rule := range r.Rules {
		idx := rule.Index
		if idx == 0 && i > 0 {
			idx = i // 兼容个别版本不返回 index 的情况
		}
		out = append(out, core.Rule{
			Index:     idx,
			Type:      rule.Type,
			Payload:   rule.Payload,
			Proxy:     rule.Proxy,
			Disabled:  rule.Extra.Disabled,
			HitCount:  rule.Extra.HitCount,
			HitAt:     rule.Extra.HitAt,
			MissCount: rule.Extra.MissCount,
			MissAt:    rule.Extra.MissAt,
		})
	}
	return out, nil
}

// RawConfig 实现 core.Core。
func (a *Adapter) RawConfig(ctx context.Context) (map[string]any, error) {
	out := map[string]any{}
	if err := a.doJSON(ctx, "/configs", 5*time.Second, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// streamJSON 打开一个流式端点并把逐条 JSON 解码到通道。
func streamJSON[T any](ctx context.Context, a *Adapter, path string) (<-chan T, error) {
	req, err := a.newRequest(ctx, path)
	if err != nil {
		return nil, err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("打开 mihomo 流 %s: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("mihomo 流 %s 返回 HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	ch := make(chan T, 8)
	go func() {
		defer close(ch)
		defer resp.Body.Close()
		dec := json.NewDecoder(bufio.NewReader(resp.Body))
		for {
			var v T
			if err := dec.Decode(&v); err != nil {
				return
			}
			select {
			case ch <- v:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

// trafficWire 是 mihomo /traffic 的线格式（camelCase）。
type trafficWire struct {
	Up        int64 `json:"up"`
	Down      int64 `json:"down"`
	UpTotal   int64 `json:"upTotal"`
	DownTotal int64 `json:"downTotal"`
}

// memoryWire 是 mihomo /memory 的线格式。
type memoryWire struct {
	Inuse   int64 `json:"inuse"`
	OSLimit int64 `json:"oslimit"`
}

// TrafficStream 实现 core.Core。
func (a *Adapter) TrafficStream(ctx context.Context) (<-chan core.Traffic, error) {
	raw, err := streamJSON[trafficWire](ctx, a, "/traffic")
	if err != nil {
		return nil, err
	}
	ch := make(chan core.Traffic, 8)
	go func() {
		defer close(ch)
		for v := range raw {
			select {
			case ch <- core.Traffic{Up: v.Up, Down: v.Down, UpTotal: v.UpTotal, DownTotal: v.DownTotal}:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

// MemoryStream 实现 core.Core。
func (a *Adapter) MemoryStream(ctx context.Context) (<-chan core.Memory, error) {
	raw, err := streamJSON[memoryWire](ctx, a, "/memory")
	if err != nil {
		return nil, err
	}
	ch := make(chan core.Memory, 8)
	go func() {
		defer close(ch)
		for v := range raw {
			select {
			case ch <- core.Memory{Inuse: v.Inuse, Limit: v.OSLimit}:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

// ConnectionsStream 实现 core.Core。
func (a *Adapter) ConnectionsStream(ctx context.Context, interval time.Duration) (<-chan []core.Connection, error) {
	if interval <= 0 {
		interval = time.Second
	}
	raw, err := streamJSON[connectionsResponse](ctx, a, fmt.Sprintf("/connections?interval=%d", interval.Milliseconds()))
	if err != nil {
		return nil, err
	}
	ch := make(chan []core.Connection, 8)
	go func() {
		defer close(ch)
		for r := range raw {
			conns, _, _, _ := r.toCore()
			select {
			case ch <- conns:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

// LogsStream 实现 core.Core。
func (a *Adapter) LogsStream(ctx context.Context, level string) (<-chan core.LogEntry, error) {
	if level == "" {
		level = "info"
	}
	raw, err := streamJSON[struct {
		Type    string `json:"type"`
		Payload string `json:"payload"`
	}](ctx, a, "/logs?level="+level+"&format=structured")
	if err != nil {
		return nil, err
	}
	ch := make(chan core.LogEntry, 16)
	go func() {
		defer close(ch)
		for entry := range raw {
			select {
			case ch <- core.LogEntry{Time: time.Now(), Level: entry.Type, Message: entry.Payload}:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}
