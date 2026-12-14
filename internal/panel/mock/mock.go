// Package mock 是面板的开发/测试用内核实现（`mirage serve --mock-core`，design §16.7 P0）。
package mock

import (
	"context"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

// Core 是确定性的假内核：数据固定，流按 tick 推送。
type Core struct {
	start time.Time
	tick  time.Duration
}

// New 创建假内核。
func New() *Core {
	return &Core{start: time.Now().Add(-3 * time.Hour), tick: time.Second}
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
		Connections: 2,
		MemoryInuse: 32 * 1024 * 1024,
		MemoryLimit: 128 * 1024 * 1024,
	}, nil
}

// Connections 实现 core.Core。
func (c *Core) Connections(context.Context) ([]core.Connection, error) {
	now := time.Now()
	return []core.Connection{
		{
			ID: "mock-1", Start: now.Add(-30 * time.Second), Host: "www.gstatic.com:443",
			Network: "tcp", Type: "HTTP", Rule: "Match", Chains: []string{"PROXY", "自动"},
			SourceIP: "127.0.0.1", SourcePort: "41000", DestinationIP: "142.250.0.1",
			DestinationPort: "443", Upload: 1024, Download: 8192,
		},
		{
			ID: "mock-2", Start: now.Add(-2 * time.Minute), Host: "github.com:443",
			Network: "tcp", Type: "HTTPS", Rule: "GeoIP", RulePayload: "CN",
			Chains: []string{"PROXY", "自动"}, SourceIP: "127.0.0.1", SourcePort: "41002",
			DestinationIP: "140.82.112.3", DestinationPort: "443", Upload: 4096, Download: 65536,
		},
	}, nil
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
