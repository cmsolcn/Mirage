//go:build !xray

// Package xray 的默认构建（未启用 `xray` build tag）占位实现。
//
// Mirage 默认二进制保持轻量（不引入 grpc/protobuf）；需要 Xray 面板能力时使用
// `make build-xray`（`go build -tags xray`）构建。
package xray

import (
	"context"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

// DefaultAPIAddr 是 Xray API 的默认地址。
const DefaultAPIAddr = "127.0.0.1:10085"

// Options 是 Xray 适配器的连接参数（占位实现仅用于编译期接口一致）。
type Options struct {
	APIAddr    string
	Binary     string
	ConfigPath string
	Timeout    time.Duration
}

// New 在默认构建中直接返回 ErrNotCompiled。
func New(opts Options) (*Adapter, error) {
	return nil, ErrNotCompiled
}

// Adapter 是占位类型（默认构建不可用）；实现 core.Core 以保持调用方编译一致。
type Adapter struct{}

var _ core.Core = (*Adapter)(nil)

func (a *Adapter) Kind() string { return "xray" }

func (a *Adapter) Meta(context.Context) (core.Meta, error) { return core.Meta{}, ErrNotCompiled }

func (a *Adapter) Overview(context.Context) (core.Overview, error) {
	return core.Overview{}, ErrNotCompiled
}

func (a *Adapter) Connections(context.Context) ([]core.Connection, error) {
	return nil, ErrNotCompiled
}

func (a *Adapter) ConnectionsStream(context.Context, time.Duration) (<-chan []core.Connection, error) {
	return nil, ErrNotCompiled
}

func (a *Adapter) Proxies(context.Context) ([]core.Proxy, error) { return nil, ErrNotCompiled }

func (a *Adapter) Rules(context.Context) ([]core.Rule, error) { return nil, ErrNotCompiled }

func (a *Adapter) RawConfig(context.Context) (map[string]any, error) { return nil, ErrNotCompiled }

func (a *Adapter) TrafficStream(context.Context) (<-chan core.Traffic, error) {
	return nil, ErrNotCompiled
}

func (a *Adapter) MemoryStream(context.Context) (<-chan core.Memory, error) {
	return nil, ErrNotCompiled
}

func (a *Adapter) LogsStream(context.Context, string) (<-chan core.LogEntry, error) {
	return nil, ErrNotCompiled
}

func (a *Adapter) Close() error { return nil }

// Probe 在默认构建（无 xray tag）下不可用。
func Probe(context.Context, string) error {
	return ErrNotCompiled
}
