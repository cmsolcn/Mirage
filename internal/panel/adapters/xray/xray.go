//go:build xray

// Package xray 实现 core.Core 的 Xray 适配（阶段二 P4，design D16/§16.6）。
//
// 通过 Xray 内置的 gRPC StatsService 读取 inbound/outbound/user 流量统计；
// Xray 没有连接列表 / 代理切换 / 规则热操作 API，这些能力返回 core.ErrUnsupported，
// 由 server 映射为 501，面板按能力降级展示。
//
// 本包仅在 `xray` build tag 下编译（依赖 grpc/protobuf）；默认构建为轻量版。
package xray

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/cmsolcn/mirage/internal/panel/adapters/xray/pb"
	"github.com/cmsolcn/mirage/internal/panel/core"
)

// DefaultAPIAddr 是 Xray API 的默认地址（与 `api` 入站一致）。
const DefaultAPIAddr = "127.0.0.1:10085"

// DefaultTimeout 是单次 gRPC 调用超时。
const DefaultTimeout = 3 * time.Second

// Options 是 Xray 适配器的连接参数。
type Options struct {
	// APIAddr 是 Xray gRPC API 地址（core.api），默认 127.0.0.1:10085。
	APIAddr string
	// Binary 是 xray 可执行文件（用于读取版本；可空）。
	Binary string
	// ConfigPath 是 xray 配置文件路径（config.live_path，用于只读展示）。
	ConfigPath string
	// Timeout 是单次 gRPC 调用超时。
	Timeout time.Duration
}

// Adapter 实现 core.Core 的只读部分。
type Adapter struct {
	apiAddr    string
	binary     string
	configPath string
	timeout    time.Duration
	conn       *grpc.ClientConn
	client     pb.StatsServiceClient
	startedAt  time.Time
}

var _ core.Core = (*Adapter)(nil)

// New 创建 Xray 适配器；不会阻塞等待内核可用（首次调用时探测）。
func New(opts Options) (*Adapter, error) {
	addr := strings.TrimSpace(opts.APIAddr)
	if addr == "" {
		addr = DefaultAPIAddr
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("创建 Xray gRPC 连接: %w", err)
	}
	return &Adapter{
		apiAddr:    addr,
		binary:     strings.TrimSpace(opts.Binary),
		configPath: strings.TrimSpace(opts.ConfigPath),
		timeout:    timeout,
		conn:       conn,
		client:     pb.NewStatsServiceClient(conn),
		startedAt:  time.Now(),
	}, nil
}

// Kind 返回 "xray"。
func (a *Adapter) Kind() string { return "xray" }

// Meta 返回内核身份；版本优先从 `xray version` 读取，失败时使用占位值。
func (a *Adapter) Meta(ctx context.Context) (core.Meta, error) {
	version := "xray(unknown)"
	binary := a.binary
	if binary == "" {
		if p, err := exec.LookPath("xray"); err == nil {
			binary = p
		}
	}
	if binary != "" {
		if v, err := a.binaryVersion(ctx, binary); err == nil && v != "" {
			version = v
		}
	}
	return core.Meta{Kind: "xray", Version: version, StartedAt: a.startedAt}, nil
}

func (a *Adapter) binaryVersion(ctx context.Context, binary string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	out, err := exec.CommandContext(cctx, binary, "version").Output()
	if err != nil {
		return "", fmt.Errorf("执行 %s version: %w", binary, err)
	}
	line := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	return strings.TrimSpace(line), nil
}

// query 调用 StatsService.QueryStats（服务端按子串匹配）。
func (a *Adapter) query(ctx context.Context, pattern string) ([]*pb.Stat, error) {
	cctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	resp, err := a.client.QueryStats(cctx, &pb.QueryStatsRequest{Pattern: pattern})
	if err != nil {
		return nil, err
	}
	return resp.GetStat(), nil
}

// sumTraffic 汇总某一方向的累计流量：优先只统计 inbound>>> 计数（避免与 outbound/user 重复），
// 若 inbound 计数不存在则回退为全部匹配项。
func (a *Adapter) sumTraffic(ctx context.Context, suffix string) (int64, error) {
	stats, err := a.query(ctx, suffix)
	if err != nil {
		return 0, err
	}
	var inbound, all int64
	for _, s := range stats {
		name := s.GetName()
		// 排除 Xray 内置 API 入站自身的 gRPC 流量（tag 约定为 api），
		// 否则面板轮询会把自己的查询字节计入流量，形成自我放大。
		if strings.Contains(name, ">>>api>>>") {
			continue
		}
		all += s.GetValue()
		if strings.HasPrefix(name, "inbound>>>") {
			inbound += s.GetValue()
		}
	}
	if inbound > 0 {
		return inbound, nil
	}
	return all, nil
}

// totals 返回累计上行/下行字节。
func (a *Adapter) totals(ctx context.Context) (up, down int64, err error) {
	if up, err = a.sumTraffic(ctx, ">>>traffic>>>uplink"); err != nil {
		return 0, 0, err
	}
	if down, err = a.sumTraffic(ctx, ">>>traffic>>>downlink"); err != nil {
		return 0, 0, err
	}
	return up, down, nil
}

func (a *Adapter) sysStats(ctx context.Context) (*pb.SysStatsResponse, error) {
	cctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	return a.client.GetSysStats(cctx, &pb.SysStatsRequest{})
}

// Overview 返回累计流量与内存；Xray 模式无连接列表，Connections 恒为 0。
func (a *Adapter) Overview(ctx context.Context) (core.Overview, error) {
	upTotal, downTotal, err := a.totals(ctx)
	if err != nil {
		return core.Overview{}, fmt.Errorf("读取 Xray 流量统计: %w", err)
	}
	ov := core.Overview{Kind: "xray", UpTotal: upTotal, DownTotal: downTotal}
	if sys, err := a.sysStats(ctx); err == nil {
		ov.MemoryInuse = int64(sys.GetAlloc())
		ov.MemoryLimit = int64(sys.GetSys())
	}
	return ov, nil
}

func unsupported(what string) error {
	return fmt.Errorf("%w: Xray 不支持%s", core.ErrUnsupported, what)
}

// Connections 返回 ErrUnsupported：Xray 无连接列表 API。
func (a *Adapter) Connections(ctx context.Context) ([]core.Connection, error) {
	return nil, unsupported("连接列表（可用 stats 按 tag 聚合，见 P4.5）")
}

// ConnectionsStream 返回 ErrUnsupported。
func (a *Adapter) ConnectionsStream(ctx context.Context, interval time.Duration) (<-chan []core.Connection, error) {
	return nil, unsupported("连接流")
}

// Proxies 返回 ErrUnsupported：Xray 无节点/分组视图。
func (a *Adapter) Proxies(ctx context.Context) ([]core.Proxy, error) {
	return nil, unsupported("代理与分组列表")
}

// Rules 返回 ErrUnsupported：Xray 无规则查询 API。
func (a *Adapter) Rules(ctx context.Context) ([]core.Rule, error) {
	return nil, unsupported("规则列表")
}

// RawConfig 返回 xray 配置文件（JSON）原文解析结果；未配置路径时返回 ErrUnsupported。
func (a *Adapter) RawConfig(ctx context.Context) (map[string]any, error) {
	if a.configPath == "" {
		return nil, unsupported("配置文件读取（未配置 config.live_path）")
	}
	data, err := os.ReadFile(a.configPath)
	if err != nil {
		return nil, fmt.Errorf("读取 Xray 配置 %s: %w", a.configPath, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("解析 Xray 配置 %s: %w", a.configPath, err)
	}
	return doc, nil
}

// TrafficStream 每秒轮询累计流量并输出增量。
func (a *Adapter) TrafficStream(ctx context.Context) (<-chan core.Traffic, error) {
	up, down, err := a.totals(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取 Xray 流量统计: %w", err)
	}
	ch := make(chan core.Traffic, 8)
	go func() {
		defer close(ch)
		prevUp, prevDown := up, down
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				u, d, err := a.totals(ctx)
				if err != nil {
					continue
				}
				point := core.Traffic{UpTotal: u, DownTotal: d}
				if u >= prevUp {
					point.Up = u - prevUp
				}
				if d >= prevDown {
					point.Down = d - prevDown
				}
				prevUp, prevDown = u, d
				select {
				case ch <- point:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return ch, nil
}

// MemoryStream 每秒轮询 Xray 运行时内存。
func (a *Adapter) MemoryStream(ctx context.Context) (<-chan core.Memory, error) {
	sys, err := a.sysStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取 Xray 运行时统计: %w", err)
	}
	ch := make(chan core.Memory, 8)
	go func() {
		defer close(ch)
		point := core.Memory{Inuse: int64(sys.GetAlloc()), Limit: int64(sys.GetSys())}
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if s, err := a.sysStats(ctx); err == nil {
					point = core.Memory{Inuse: int64(s.GetAlloc()), Limit: int64(s.GetSys())}
				}
				select {
				case ch <- point:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return ch, nil
}

// LogsStream 返回 ErrUnsupported：Xray 无日志推送 API（后续轮询 journal）。
func (a *Adapter) LogsStream(ctx context.Context, level string) (<-chan core.LogEntry, error) {
	return nil, unsupported("日志推送（后续可轮询 journal）")
}

// Close 关闭 gRPC 连接。
func (a *Adapter) Close() error {
	if a.conn != nil {
		return a.conn.Close()
	}
	return nil
}

// TagStats 按 inbound/outbound/user 标签聚合累计流量（P4.2）。
// Xray 统计名格式：inbound>>>tag>>>traffic>>>uplink|downlink。
func (a *Adapter) TagStats(ctx context.Context) ([]core.TagStat, error) {
	upStats, err := a.query(ctx, ">>>traffic>>>uplink")
	if err != nil {
		return nil, fmt.Errorf("读取 Xray 标签统计: %w", err)
	}
	downStats, err := a.query(ctx, ">>>traffic>>>downlink")
	if err != nil {
		return nil, fmt.Errorf("读取 Xray 标签统计: %w", err)
	}
	agg := make(map[string]*core.TagStat)
	add := func(stats []*pb.Stat, up bool) {
		for _, s := range stats {
			parts := strings.Split(s.GetName(), ">>>")
			if len(parts) != 4 {
				continue
			}
			kind, tag := parts[0], parts[1]
			if kind != "inbound" && kind != "outbound" && kind != "user" {
				continue
			}
			if tag == "api" { // 排除面板自身 API 流量
				continue
			}
			key := kind + ">>>" + tag
			st, ok := agg[key]
			if !ok {
				st = &core.TagStat{Kind: kind, Tag: tag}
				agg[key] = st
			}
			if up {
				st.Up += s.GetValue()
			} else {
				st.Down += s.GetValue()
			}
		}
	}
	add(upStats, true)
	add(downStats, false)
	out := make([]core.TagStat, 0, len(agg))
	for _, st := range agg {
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Tag < out[j].Tag
	})
	return out, nil
}

var _ core.TagReader = (*Adapter)(nil)

// Probe 通过 GetSysStats 探测 Xray API 是否可用（配置下发后的健康检查）。
func Probe(ctx context.Context, apiAddr string) error {
	addr := strings.TrimSpace(apiAddr)
	if addr == "" {
		addr = DefaultAPIAddr
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("创建 Xray gRPC 连接: %w", err)
	}
	defer conn.Close()
	cctx, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()
	if _, err := pb.NewStatsServiceClient(conn).GetSysStats(cctx, &pb.SysStatsRequest{}); err != nil {
		return fmt.Errorf("Xray API 探测失败: %w", err)
	}
	return nil
}
