// Package mock 是面板的开发/测试用内核实现（`mirage serve --mock-core`，design §16.7 P0）。
package mock

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

// Options 控制假内核的规模（P1 起用于 500/5000 连接渲染与预算验证）。
type Options struct {
	// Connections 是假连接数量；<=0 时使用默认 2 条。
	Connections int
	// Tick 是流量/内存流的推送间隔；<=0 时使用 1s。
	Tick time.Duration
}

// Core 是确定性的假内核：数据固定，流按 tick 推送；P2 起支持交互式状态变更。
type Core struct {
	mu    sync.Mutex
	start time.Time
	tick  time.Duration
	conns int

	closed          map[string]bool
	closedAll       bool
	selected        map[string]string // 分组 -> 当前选择
	disabled        map[int]bool      // 规则禁用
	logLevel        string
	providerUpd     map[string]time.Time
	delayResults    map[string]int
	runtime         map[string]any // PATCH /configs 的运行配置覆盖
	ruleProviderUpd time.Time
	fakeipFlushes   int
	dnsFlushes      int
}

// New 创建默认假内核（2 条连接）。
func New() *Core { return NewWithOptions(Options{}) }

// NewWithOptions 创建指定规模的假内核。
func NewWithOptions(opts Options) *Core {
	if opts.Connections <= 0 {
		opts.Connections = 2
	}
	if opts.Tick <= 0 {
		opts.Tick = time.Second
	}
	return &Core{
		start:        time.Now().Add(-3 * time.Hour),
		tick:         opts.Tick,
		conns:        opts.Connections,
		closed:       make(map[string]bool),
		selected:     map[string]string{"PROXY": "自动", "自动": "node-a"},
		disabled:     make(map[int]bool),
		logLevel:     "info",
		providerUpd:  make(map[string]time.Time),
		delayResults: make(map[string]int),
		runtime: map[string]any{
			"mode":              "rule",
			"log-level":         "info",
			"allow-lan":         false,
			"mixed-port":        17890,
			"ipv6":              false,
			"bind-address":      "*",
			"interface-name":    "",
			"routing-mark":      0,
			"tcp-concurrent":    false,
			"unified-delay":     true,
			"find-process-mode": "off",
		},
		ruleProviderUpd: time.Now().Add(-time.Hour),
	}
}

// Kind 实现 core.Core。
func (c *Core) Kind() string { return "mock" }

// Meta 实现 core.Core。
func (c *Core) Meta(context.Context) (core.Meta, error) {
	return core.Meta{Kind: "mock", Version: "mock-1.0.0", StartedAt: c.start}, nil
}

// Overview 实现 core.Core。
func (c *Core) Overview(context.Context) (core.Overview, error) {
	conns, _ := c.Connections(context.Background())
	return core.Overview{
		Kind:        "mock",
		Version:     "mock-1.0.0",
		Mode:        "rule",
		Up:          2048,
		Down:        8192,
		UpTotal:     1024 * 1024,
		DownTotal:   64 * 1024 * 1024,
		Connections: len(conns),
		MemoryInuse: 32 * 1024 * 1024,
		MemoryLimit: 128 * 1024 * 1024,
	}, nil
}

// Connections 实现 core.Core：按 Options.Connections 生成确定性连接（跳过已关闭）。
func (c *Core) Connections(context.Context) ([]core.Connection, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closedAll {
		return []core.Connection{}, nil
	}
	now := time.Now()
	type tmpl struct {
		host, rule, payload, destIP, typ string
		upload, download                 int64
	}
	templates := []tmpl{
		{host: "www.gstatic.com:443", rule: "Match", payload: "", destIP: "142.250.0.1", typ: "HTTP", upload: 1024, download: 8192},
		{host: "github.com:443", rule: "GeoIP", payload: "CN", destIP: "140.82.112.3", typ: "HTTPS", upload: 4096, download: 65536},
		{host: "cdn.example.com:443", rule: "DomainSuffix", payload: "example.com", destIP: "203.0.113.10", typ: "HTTPS", upload: 2048, download: 32768},
		{host: "api.telegram.org:443", rule: "RuleSet", payload: "telegram", destIP: "198.51.100.7", typ: "HTTPS", upload: 512, download: 16384},
	}
	out := make([]core.Connection, 0, c.conns)
	for i := 0; i < c.conns; i++ {
		id := fmt.Sprintf("mock-%d", i+1)
		if c.closed[id] {
			continue
		}
		t := templates[i%len(templates)]
		out = append(out, core.Connection{
			ID:              id,
			Start:           now.Add(-time.Duration(30+i*7) * time.Second),
			Host:            t.host,
			Network:         "tcp",
			Type:            t.typ,
			Rule:            t.rule,
			RulePayload:     t.payload,
			Chains:          []string{"PROXY", "自动"},
			SourceIP:        "127.0.0.1",
			SourcePort:      fmt.Sprintf("%d", 41000+i%200),
			DestinationIP:   t.destIP,
			DestinationPort: "443",
			Upload:          t.upload,
			Download:        t.download,
		})
	}
	return out, nil
}

// Proxies 实现 core.Core。
func (c *Core) Proxies(context.Context) ([]core.Proxy, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	return []core.Proxy{
		// mihomo 内置策略/虚拟组：UI 应过滤出真实节点并隐藏 GLOBAL 内置组（与真实内核一致）。
		{Name: "GLOBAL", Type: "select", Now: c.selected["PROXY"], Group: true,
			All: []string{"PROXY", "自动", "DIRECT", "node-a", "node-b"}},
		{Name: "PROXY", Type: "select", Now: c.selected["PROXY"], Group: true,
			All:     []string{"自动", "DIRECT", "node-a", "node-b"},
			History: []core.DelayPoint{{Time: now.Add(-time.Minute), Delay: 120}}},
		{Name: "自动", Type: "url-test", Group: true, Now: c.selected["自动"],
			All:     []string{"node-a", "node-b"},
			History: []core.DelayPoint{{Time: now.Add(-time.Minute), Delay: 120}}},
		{Name: "COMPATIBLE", Type: "compatible", Alive: true},
		{Name: "DIRECT", Type: "direct", Alive: true},
		{Name: "PASS", Type: "pass", Alive: true},
		{Name: "PASS-RULE", Type: "passrule", Alive: true},
		{Name: "REJECT", Type: "reject", Alive: true},
		{Name: "REJECT-DROP", Type: "rejectdrop", Alive: true},
		{Name: "node-a", Type: "vless", Alive: true, Delay: 120,
			History: []core.DelayPoint{{Time: now.Add(-time.Minute), Delay: 120}}},
		{Name: "node-b", Type: "vless", Alive: true, Delay: 240,
			History: []core.DelayPoint{{Time: now.Add(-time.Minute), Delay: 240}}},
	}, nil
}

// Rules 实现 core.Core。
func (c *Core) Rules(context.Context) ([]core.Rule, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return []core.Rule{
		{Index: 0, Type: "GeoIP", Payload: "CN", Proxy: "DIRECT", Disabled: c.disabled[0], HitCount: 42, HitAt: "2026-12-14T16:00:00+08:00", MissCount: 3, MissAt: "2026-12-14T16:01:00+08:00"},
		{Index: 1, Type: "Match", Proxy: "PROXY", Disabled: c.disabled[1], HitCount: 7, HitAt: "2026-12-14T16:02:00+08:00"},
	}, nil
}

// RawConfig 实现 core.Core（secret 会被 serve 脱敏后再返回）。
func (c *Core) RawConfig(context.Context) (map[string]any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]any{
		"external-controller": "127.0.0.1:19090",
		"secret":              "mock-secret-should-be-masked",
		"tun": map[string]any{
			"enable": false,
			"stack":  "System",
		},
	}
	for k, v := range c.runtime {
		out[k] = v
	}
	out["log-level"] = c.logLevel
	return out, nil
}

// CloseConnection 实现 core.Controller。
func (c *Core) CloseConnection(_ context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("连接 id 为空")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed[id] = true
	return nil
}

// CloseAllConnections 实现 core.Controller。
func (c *Core) CloseAllConnections(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closedAll = true
	return nil
}

// SelectProxy 实现 core.Controller。
func (c *Core) SelectProxy(_ context.Context, group, name string) error {
	valid := map[string]map[string]bool{
		"PROXY": {"自动": true, "DIRECT": true, "node-a": true, "node-b": true},
		"自动":    {"node-a": true, "node-b": true},
	}
	nodes, ok := valid[group]
	if !ok {
		return fmt.Errorf("分组 %q 不存在", group)
	}
	if !nodes[name] {
		return fmt.Errorf("节点 %q 不在分组 %q 中", name, group)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.selected[group] = name
	return nil
}

// TestDelay 实现 core.Controller。
func (c *Core) TestDelay(_ context.Context, proxy, _ string, _ time.Duration) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch proxy {
	case "node-a", "node-b", "自动", "PROXY":
	default:
		return 0, fmt.Errorf("节点 %q 不存在", proxy)
	}
	if d, ok := c.delayResults[proxy]; ok {
		return d, nil
	}
	return 42 + len(proxy)*7, nil
}

// UpdateProvider 实现 core.Controller。
func (c *Core) UpdateProvider(_ context.Context, name string) error {
	if name != "mock-sub" {
		return fmt.Errorf("provider %q 不存在", name)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.providerUpd[name] = time.Now()
	return nil
}

// HealthCheckProvider 实现 core.Controller。
func (c *Core) HealthCheckProvider(_ context.Context, name string) error {
	if name != "mock-sub" {
		return fmt.Errorf("provider %q 不存在", name)
	}
	return nil
}

// SetRulesDisabled 实现 core.Controller。
func (c *Core) SetRulesDisabled(_ context.Context, disabled map[int]bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for idx, off := range disabled {
		if idx < 0 || idx > 1 {
			return fmt.Errorf("规则下标 %d 越界", idx)
		}
		c.disabled[idx] = off
	}
	return nil
}

// SetLogLevel 实现 core.Controller。
func (c *Core) SetLogLevel(_ context.Context, level string) error {
	switch level {
	case "silent", "error", "warning", "info", "debug":
	default:
		return fmt.Errorf("不支持的日志级别 %q", level)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logLevel = level
	return nil
}

// Providers 实现 core.ProviderReader。
func (c *Core) Providers(context.Context) ([]core.Provider, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	updated := time.Now().Add(-time.Hour)
	if t, ok := c.providerUpd["mock-sub"]; ok {
		updated = t
	}
	return []core.Provider{{
		Name:        "mock-sub",
		Type:        "Proxy",
		VehicleType: "HTTP",
		UpdatedAt:   updated.Format(time.RFC3339),
		ProxyCount:  2,
	}}, nil
}

// ProviderDetail 实现 core.ProviderDetailReader。
func (c *Core) ProviderDetail(_ context.Context, name string) (*core.ProviderDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	name = strings.TrimSpace(name)
	if name != "mock-sub" {
		return nil, fmt.Errorf("provider %q 不存在", name)
	}
	updated := time.Now().Add(-time.Hour)
	if t, ok := c.providerUpd[name]; ok {
		updated = t
	}
	return &core.ProviderDetail{
		Name:        name,
		Type:        "Proxy",
		VehicleType: "HTTP",
		UpdatedAt:   updated.Format(time.RFC3339),
		Proxies: []core.ProviderProxy{
			{Name: "node-a", Type: "Vless", Alive: true, Delay: 42},
			{Name: "node-b", Type: "Vless", Alive: true, Delay: 77},
		},
	}, nil
}

// TrafficStream 实现 core.Core。
func (c *Core) TrafficStream(ctx context.Context) (<-chan core.Traffic, error) {
	ch := make(chan core.Traffic, 1)
	go func() {
		defer close(ch)
		t := time.NewTicker(c.tick)
		defer t.Stop()
		upTotal, downTotal := int64(1024*1024), int64(64*1024*1024)
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				upTotal += 2048
				downTotal += 8192
				select {
				case ch <- core.Traffic{Up: 2048, Down: 8192, UpTotal: upTotal, DownTotal: downTotal}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return ch, nil
}

// MemoryStream 实现 core.Core。
func (c *Core) MemoryStream(ctx context.Context) (<-chan core.Memory, error) {
	ch := make(chan core.Memory, 1)
	go func() {
		defer close(ch)
		t := time.NewTicker(c.tick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				select {
				case ch <- core.Memory{Inuse: 32 * 1024 * 1024, Limit: 128 * 1024 * 1024}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return ch, nil
}

// ConnectionsStream 实现 core.Core。
func (c *Core) ConnectionsStream(ctx context.Context, interval time.Duration) (<-chan []core.Connection, error) {
	if interval <= 0 {
		interval = time.Second
	}
	ch := make(chan []core.Connection, 1)
	go func() {
		defer close(ch)
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				conns, _ := c.Connections(ctx)
				select {
				case ch <- conns:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return ch, nil
}

// LogsStream 实现 core.Core。
func (c *Core) LogsStream(ctx context.Context, _ string) (<-chan core.LogEntry, error) {
	ch := make(chan core.LogEntry, 8)
	go func() {
		defer close(ch)
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				c.mu.Lock()
				level := c.logLevel
				c.mu.Unlock()
				select {
				case ch <- core.LogEntry{Time: now, Level: level, Message: "mock 日志：内核事件"}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return ch, nil
}

// TestGroupDelay 实现 core.Controller。
func (c *Core) TestGroupDelay(_ context.Context, group, _ string, _ time.Duration) (map[string]int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch group {
	case "PROXY", "自动":
	default:
		return nil, fmt.Errorf("分组 %q 不存在", group)
	}
	return map[string]int{"DIRECT": 12, "自动": 42, "node-a": 42, "node-b": 77}, nil
}

// PatchConfig 实现 core.Controller：只接受运行配置白名单（与 server 校验一致）。
func (c *Core) PatchConfig(_ context.Context, patch map[string]any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, v := range patch {
		switch k {
		case "mode", "log-level", "allow-lan", "mixed-port", "ipv6", "bind-address",
			"interface-name", "routing-mark", "tcp-concurrent", "unified-delay",
			"find-process-mode", "tun":
			c.runtime[k] = v
			if k == "log-level" {
				if lv, ok := v.(string); ok {
					c.logLevel = lv
				}
			}
		default:
			return fmt.Errorf("不支持修改运行配置项 %q", k)
		}
	}
	return nil
}

// FlushFakeIP 实现 core.Controller。
func (c *Core) FlushFakeIP(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fakeipFlushes++
	return nil
}

// FlushDNSCache 实现 core.Controller。
func (c *Core) FlushDNSCache(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dnsFlushes++
	return nil
}

// RuleProviders 实现 core.RuleProviderReader。
func (c *Core) RuleProviders(context.Context) ([]core.RuleProvider, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return []core.RuleProvider{
		{Name: "geosite-cn", Type: "Rule", VehicleType: "HTTP", Behavior: "domain", Format: "yaml", RuleCount: 1200, UpdatedAt: c.ruleProviderUpd.Format(time.RFC3339)},
		{Name: "geoip-cn", Type: "Rule", VehicleType: "File", Behavior: "ipcidr", Format: "yaml", RuleCount: 300, UpdatedAt: c.ruleProviderUpd.Format(time.RFC3339)},
	}, nil
}

// UpdateRuleProvider 实现 core.Controller。
func (c *Core) UpdateRuleProvider(_ context.Context, name string) error {
	if name != "geosite-cn" && name != "geoip-cn" {
		return fmt.Errorf("规则 provider %q 不存在", name)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ruleProviderUpd = time.Now()
	return nil
}

// Close 实现 core.Core。
func (c *Core) Close() error { return nil }

// mockDNSRecords 是 mock 内核的内置 DNS 记录（P14）：name → qtype → data。
var mockDNSRecords = map[string]map[string][]string{
	"example.com":      {"A": {"203.0.113.10", "203.0.113.11"}, "AAAA": {"2001:db8::10"}, "MX": {"10 mail.example.com."}, "NS": {"ns1.example.com."}, "TXT": {`"v=spf1 -all"`}},
	"www.example.com":  {"CNAME": {"example.com."}},
	"mail.example.com": {"A": {"203.0.113.25"}},
	"github.com":       {"A": {"140.82.112.3"}},
	"ipv6.example.com": {"AAAA": {"2001:db8::1"}},
}

// mockDNSAllowed 是 mock 支持的查询类型。
var mockDNSAllowed = map[string]bool{
	"A": true, "AAAA": true, "CNAME": true, "MX": true, "NS": true, "PTR": true,
	"TXT": true, "SRV": true, "HTTPS": true, "SVCB": true, "CAA": true,
}

// DNSQuery 实现 core.DNSTester：确定性内置回答（P14）。
func (c *Core) DNSQuery(ctx context.Context, name, qtype string) (*core.DNSResult, error) {
	qtype = strings.ToUpper(strings.TrimSpace(qtype))
	if qtype == "" {
		qtype = "A"
	}
	if !mockDNSAllowed[qtype] {
		return nil, fmt.Errorf("不支持的查询类型 %q", qtype)
	}
	n := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	if n == "" {
		return nil, errors.New("域名为空")
	}
	res := &core.DNSResult{Status: 0, RCode: "NOERROR", Answers: []core.DNSAnswer{}}
	if n == "nxdomain.invalid" {
		res.Status = 3
		res.RCode = "NXDOMAIN"
		return res, nil
	}
	records, known := mockDNSRecords[n]
	if !known {
		if qtype == "A" {
			res.Answers = append(res.Answers, core.DNSAnswer{Name: n + ".", Type: "A", TTL: 60, Data: "203.0.113.1"})
		}
		return res, nil
	}
	for _, data := range records[qtype] {
		res.Answers = append(res.Answers, core.DNSAnswer{Name: n + ".", Type: qtype, TTL: 300, Data: data})
	}
	return res, nil
}

// 编译期断言：mock 实现完整 Core + P2 控制能力。
var (
	_ core.Core                 = (*Core)(nil)
	_ core.Controller           = (*Core)(nil)
	_ core.ProviderReader       = (*Core)(nil)
	_ core.ProviderDetailReader = (*Core)(nil)
	_ core.RuleProviderReader   = (*Core)(nil)
	_ core.DNSTester            = (*Core)(nil)
)

// sortedKeys 便于确定性输出（当前未使用，保留给后续扩展）。
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
