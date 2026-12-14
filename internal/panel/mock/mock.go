// Package mock 是面板的开发/测试用内核实现（`mirage serve --mock-core`，design §16.7 P0）。
package mock

import (
	"context"
	"fmt"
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

// Core 是确定性的假内核：数据固定，流按 tick 推送。
type Core struct {
	start time.Time
	tick  time.Duration
	conns int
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
	return &Core{start: time.Now().Add(-3 * time.Hour), tick: opts.Tick, conns: opts.Connections}
}

// Kind 实现 core.Core。
func (c *Core) Kind() string { return "mock" }

// Meta 实现 core.Core。
func (c *Core) Meta(context.Context) (core.Meta, error) {
	return core.Meta{Kind: "mock", Version: "mock-1.0.0", StartedAt: c.start}, nil
}

// Overview 实现 core.Core。
func (c *Core) Overview(context.Context) (core.Overview, error) {
	return core.Overview{
		Kind:        "mock",
		Version:     "mock-1.0.0",
		Mode:        "rule",
		Up:          2048,
		Down:        8192,
		UpTotal:     1024 * 1024,
		DownTotal:   64 * 1024 * 1024,
		Connections: c.conns,
		MemoryInuse: 32 * 1024 * 1024,
		MemoryLimit: 128 * 1024 * 1024,
	}, nil
}

// Connections 实现 core.Core：按 Options.Connections 生成确定性连接。
func (c *Core) Connections(context.Context) ([]core.Connection, error) {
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
		t := templates[i%len(templates)]
		out = append(out, core.Connection{
			ID:              fmt.Sprintf("mock-%d", i+1),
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
	now := time.Now()
	return []core.Proxy{
		{Name: "PROXY", Type: "select", Now: "自动", Group: true},
		{Name: "自动", Type: "url-test", Group: true,
			History: []core.DelayPoint{{Time: now.Add(-time.Minute), Delay: 120}}},
		{Name: "node-a", Type: "vless", Alive: true, Delay: 120,
			History: []core.DelayPoint{{Time: now.Add(-time.Minute), Delay: 120}}},
		{Name: "node-b", Type: "vless", Alive: true, Delay: 240,
			History: []core.DelayPoint{{Time: now.Add(-time.Minute), Delay: 240}}},
	}, nil
}

// Rules 实现 core.Core。
func (c *Core) Rules(context.Context) ([]core.Rule, error) {
	return []core.Rule{
		{Type: "GeoIP", Payload: "CN", Proxy: "DIRECT"},
		{Type: "Match", Proxy: "PROXY"},
	}, nil
}

// RawConfig 实现 core.Core（secret 会被 serve 脱敏后再返回）。
func (c *Core) RawConfig(context.Context) (map[string]any, error) {
	return map[string]any{
		"mixed-port":          17890,
		"mode":                "rule",
		"external-controller": "127.0.0.1:19090",
		"secret":              "mock-secret-should-be-masked",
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
func (c *Core) LogsStream(ctx context.Context, level string) (<-chan core.LogEntry, error) {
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

// Close 实现 core.Core。
func (c *Core) Close() error { return nil }
