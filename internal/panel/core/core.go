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
	// All 是分组可选的成员名列表（仅分组；来自内核 /proxies 的 all）。
	All []string `json:"all,omitempty"`
}

// Rule 是内核规则。
type Rule struct {
	Index     int    `json:"index"`
	Type      string `json:"type"`
	Payload   string `json:"payload"`
	Proxy     string `json:"proxy"`
	Disabled  bool   `json:"disabled,omitempty"`
	HitCount  int64  `json:"hit_count"`
	HitAt     string `json:"hit_at,omitempty"`
	MissCount int64  `json:"miss_count"`
	MissAt    string `json:"miss_at,omitempty"`
}

// Provider 是代理 provider（订阅集合）的概要信息。
type Provider struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	VehicleType string `json:"vehicle_type,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
	ProxyCount  int    `json:"proxy_count"`
}

// ProviderProxy 是 provider 内的一个代理节点。
type ProviderProxy struct {
	Name    string       `json:"name"`
	Type    string       `json:"type,omitempty"`
	Alive   bool         `json:"alive"`
	Delay   int          `json:"delay,omitempty"`
	History []DelayPoint `json:"history,omitempty"`
}

// ProviderDetail 是代理 provider 的详情（含节点列表）。
type ProviderDetail struct {
	Name        string          `json:"name"`
	Type        string          `json:"type,omitempty"`
	VehicleType string          `json:"vehicle_type,omitempty"`
	TestURL     string          `json:"test_url,omitempty"`
	UpdatedAt   string          `json:"updated_at,omitempty"`
	Proxies     []ProviderProxy `json:"proxies"`
}

// RuleProvider 是规则 provider（rule-set 集合）的概要信息。
type RuleProvider struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	VehicleType string `json:"vehicle_type,omitempty"`
	Behavior    string `json:"behavior,omitempty"`
	Format      string `json:"format,omitempty"`
	RuleCount   int    `json:"rule_count"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

// LogEntry 是内核日志的一行。
type LogEntry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// Controller 是面板 P2 交互操作对应的内核控制接口。
// 内核不支持某项能力时返回 ErrUnsupported（服务端映射 HTTP 501）。
type Controller interface {
	// CloseConnection 关闭指定连接。
	CloseConnection(ctx context.Context, id string) error
	// CloseAllConnections 关闭全部连接。
	CloseAllConnections(ctx context.Context) error
	// SelectProxy 在分组内选择节点。
	SelectProxy(ctx context.Context, group, name string) error
	// TestDelay 测试节点延迟（毫秒）。
	TestDelay(ctx context.Context, proxy, url string, timeout time.Duration) (int, error)
	// UpdateProvider 触发 provider 更新。
	UpdateProvider(ctx context.Context, name string) error
	// HealthCheckProvider 触发 provider 健康检查。
	HealthCheckProvider(ctx context.Context, name string) error
	// SetRulesDisabled 按规则下标设置禁用状态（临时，重启复位）。
	SetRulesDisabled(ctx context.Context, disabled map[int]bool) error
	// SetLogLevel 修改内核日志级别。
	SetLogLevel(ctx context.Context, level string) error
	// TestGroupDelay 测试分组内所有节点延迟（毫秒）。
	TestGroupDelay(ctx context.Context, group, url string, timeout time.Duration) (map[string]int, error)
	// PatchConfig 修改内核运行配置（不落盘，重启后恢复）。
	PatchConfig(ctx context.Context, patch map[string]any) error
	// FlushFakeIP 清空 fake-ip 缓存。
	FlushFakeIP(ctx context.Context) error
	// FlushDNSCache 清空 DNS 缓存。
	FlushDNSCache(ctx context.Context) error
	// UpdateRuleProvider 触发规则 provider 更新。
	UpdateRuleProvider(ctx context.Context, name string) error
}

// ProviderReader 是代理 provider 列表的可选读取能力。
type ProviderReader interface {
	Providers(ctx context.Context) ([]Provider, error)
}

// ProviderDetailReader 是单个代理 provider 详情的可选读取能力。
type ProviderDetailReader interface {
	ProviderDetail(ctx context.Context, name string) (*ProviderDetail, error)
}

// RuleProviderReader 是规则 provider 列表的可选读取能力。
type RuleProviderReader interface {
	RuleProviders(ctx context.Context) ([]RuleProvider, error)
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

// TagStat 是按 inbound/outbound/user 标签聚合的流量统计（Xray，P4.2）。
type TagStat struct {
	// Kind 为 inbound / outbound / user。
	Kind string `json:"kind"`
	// Tag 是入站/出站 tag 或用户 email。
	Tag string `json:"tag"`
	// Up / Down 是累计字节数。
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

// TagReader 是按标签聚合流量的可选读取能力（Xray 实现；mihomo 不实现）。
type TagReader interface {
	// TagStats 返回按 kind+tag 聚合的累计流量。
	TagStats(ctx context.Context) ([]TagStat, error)
}

// DNSAnswer 是 DNS 查询返回的一条记录（P14）。
type DNSAnswer struct {
	// Name 是记录所属域名（带尾点）。
	Name string `json:"name"`
	// Type 是记录类型（A/AAAA/CNAME/...）。
	Type string `json:"type"`
	// TTL 是缓存秒数。
	TTL int `json:"ttl"`
	// Data 是记录值。
	Data string `json:"data"`
}

// DNSResult 是一次经内核 DNS 的查询测试结果（P14）。
type DNSResult struct {
	// Status 是 DNS 响应码数值（0=NOERROR）。
	Status int `json:"status"`
	// RCode 是状态码文本（NOERROR/NXDOMAIN/SERVFAIL/...）。
	RCode string `json:"rcode"`
	// Answers 是答案记录（可能为空）。
	Answers []DNSAnswer `json:"answers"`
}

// DNSTester 是经内核 DNS 模块做只读查询测试的可选能力（mihomo 实现；Xray 不实现）。
type DNSTester interface {
	// DNSQuery 经内核 DNS 解析 name（qtype 为 A/AAAA/...）。
	DNSQuery(ctx context.Context, name, qtype string) (*DNSResult, error)
}
