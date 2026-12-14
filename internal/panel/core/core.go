// Package core 定义面板的统一核心抽象（阶段二，design D12/D16/§16）。
//
// mihomo 与 Xray 适配器各自实现 Core；面板只依赖本包的类型与接口，
// 不直接感知某个内核的 REST/gRPC 细节。
package core

import (
	"context"
	"errors"
	"time"
)

// ErrUnsupported 表示当前内核不支持该能力（例如 Xray 没有连接列表 API）。
var ErrUnsupported = errors.New("当前内核不支持该能力")

// Meta 是内核的身份与版本信息。
type Meta struct {
	Kind      string    `json:"kind"`
	Version   string    `json:"version"`
	StartedAt time.Time `json:"started_at,omitempty"`
}

// Overview 是总览页的一次性快照。
type Overview struct {
	Kind        string `json:"kind"`
	Version     string `json:"version"`
	Mode        string `json:"mode,omitempty"`
	Up          int64  `json:"up"`
	Down        int64  `json:"down"`
	UpTotal     int64  `json:"up_total"`
	DownTotal   int64  `json:"down_total"`
	Connections int    `json:"connections"`
	MemoryInuse int64  `json:"memory_inuse"`
	MemoryLimit int64  `json:"memory_limit"`
}

// Traffic 是 1Hz 流量采样。
type Traffic struct {
	Up        int64 `json:"up"`
	Down      int64 `json:"down"`
	UpTotal   int64 `json:"up_total"`
	DownTotal int64 `json:"down_total"`
}

// Memory 是 1Hz 内存采样。
type Memory struct {
	Inuse int64 `json:"inuse"`
	Limit int64 `json:"limit"`
}

// Connection 是内核连接列表中的一条（字段为两个内核的并集，缺失时为空）。
type Connection struct {
	ID              string    `json:"id"`
	Start           time.Time `json:"start"`
	Host            string    `json:"host,omitempty"`
	Network         string    `json:"network,omitempty"`
	Type            string    `json:"type,omitempty"`
	Rule            string    `json:"rule,omitempty"`
	RulePayload     string    `json:"rule_payload,omitempty"`
	Chains          []string  `json:"chains,omitempty"`
	SourceIP        string    `json:"source_ip,omitempty"`
	SourcePort      string    `json:"source_port,omitempty"`
	DestinationIP   string    `json:"destination_ip,omitempty"`
	DestinationPort string    `json:"destination_port,omitempty"`
	InboundName     string    `json:"inbound_name,omitempty"`
	Process         string    `json:"process,omitempty"`
	SniffHost       string    `json:"sniff_host,omitempty"`
	Upload          int64     `json:"upload"`
	Download        int64     `json:"download"`
	UploadSpeed     int64     `json:"upload_speed"`
	DownloadSpeed   int64     `json:"download_speed"`
}

// DelayPoint 是代理延迟历史的一个采样点。
type DelayPoint struct {
	Time  time.Time `json:"time"`
	Delay int       `json:"delay"`
}

// Proxy 是代理/节点。
type Proxy struct {
	Name    string       `json:"name"`
	Type    string       `json:"type"`
	Now     string       `json:"now,omitempty"`
	Alive   bool         `json:"alive"`
	Delay   int          `json:"delay"`
	History []DelayPoint `json:"history,omitempty"`
	Group   bool         `json:"group"`
}

// Rule 是内核规则。
type Rule struct {
	Type    string `json:"type"`
	Payload string `json:"payload"`
	Proxy   string `json:"proxy"`
}

// LogEntry 是内核日志的一行。
type LogEntry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// Core 是面板依赖的内核接口。只读数据为请求-响应；高频数据为流。
// 所有方法都必须在 context 取消时返回。
type Core interface {
	// Kind 返回内核种类（mihomo / xray / mock）。
	Kind() string
	// Meta 返回内核版本等身份信息。
	Meta(ctx context.Context) (Meta, error)
	// Overview 返回总览快照。
	Overview(ctx context.Context) (Overview, error)
	// Connections 返回当前连接列表；不支持时返回 ErrUnsupported。
	Connections(ctx context.Context) ([]Connection, error)
	// Proxies 返回代理与分组；不支持时返回 ErrUnsupported。
	Proxies(ctx context.Context) ([]Proxy, error)
	// Rules 返回规则列表；不支持时返回 ErrUnsupported。
	Rules(ctx context.Context) ([]Rule, error)
	// RawConfig 返回内核原始配置（敏感字段由调用方脱敏）。
	RawConfig(ctx context.Context) (map[string]any, error)
	// TrafficStream 返回 1Hz 流量采样流。
	TrafficStream(ctx context.Context) (<-chan Traffic, error)
	// MemoryStream 返回 1Hz 内存采样流；不支持时返回 ErrUnsupported。
	MemoryStream(ctx context.Context) (<-chan Memory, error)
	// ConnectionsStream 返回按 interval 推送的连接快照流。
	ConnectionsStream(ctx context.Context, interval time.Duration) (<-chan []Connection, error)
	// LogsStream 返回日志流（level 为 debug/info/warning/error）。
	LogsStream(ctx context.Context, level string) (<-chan LogEntry, error)
	// Close 释放适配器资源。
	Close() error
}
