//go:build xray

package xray

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/cmsolcn/mirage/internal/panel/adapters/xray/pb"
	"github.com/cmsolcn/mirage/internal/panel/core"
)

// fakeStats 是内存 StatsService，按计数器的实时值响应查询。
type fakeStats struct {
	pb.UnimplementedStatsServiceServer
	mu                       sync.Mutex
	inboundUp, inboundDown   int64
	outboundUp, outboundDown int64
	userUp, userDown         int64
	alloc, sys               uint64
}

func (f *fakeStats) QueryStats(ctx context.Context, req *pb.QueryStatsRequest) (*pb.QueryStatsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pattern := req.GetPattern()
	var stats []*pb.Stat
	add := func(name string, value int64) {
		if value != 0 {
			stats = append(stats, &pb.Stat{Name: name, Value: value})
		}
	}
	switch {
	case strings.Contains(pattern, "uplink"):
		add("inbound>>>node-a>>>traffic>>>uplink", f.inboundUp)
		add("outbound>>>node-a>>>traffic>>>uplink", f.outboundUp)
		add("user>>>user1>>>traffic>>>uplink", f.userUp)
	case strings.Contains(pattern, "downlink"):
		add("inbound>>>node-a>>>traffic>>>downlink", f.inboundDown)
		add("outbound>>>node-a>>>traffic>>>downlink", f.outboundDown)
		add("user>>>user1>>>traffic>>>downlink", f.userDown)
	}
	return &pb.QueryStatsResponse{Stat: stats}, nil
}

func (f *fakeStats) GetSysStats(ctx context.Context, req *pb.SysStatsRequest) (*pb.SysStatsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return &pb.SysStatsResponse{Alloc: f.alloc, Sys: f.sys, Uptime: 42}, nil
}

func startFake(t *testing.T) (*fakeStats, string) {
	t.Helper()
	fake := &fakeStats{inboundUp: 1000, inboundDown: 2000, outboundUp: 5000, outboundDown: 6000, alloc: 1024, sys: 4096}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听: %v", err)
	}
	srv := grpc.NewServer()
	pb.RegisterStatsServiceServer(srv, fake)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return fake, lis.Addr().String()
}

func newTestAdapter(t *testing.T, addr string) *Adapter {
	t.Helper()
	a, err := New(Options{APIAddr: addr, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a
}

func TestOverview(t *testing.T) {
	_, addr := startFake(t)
	a := newTestAdapter(t, addr)
	ov, err := a.Overview(context.Background())
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	// 只统计 inbound>>>，避免与 outbound/user 重复。
	if ov.UpTotal != 1000 || ov.DownTotal != 2000 {
		t.Fatalf("totals = %d/%d, want 1000/2000", ov.UpTotal, ov.DownTotal)
	}
	if ov.Kind != "xray" || ov.Connections != 0 {
		t.Fatalf("overview kind/connections = %q/%d", ov.Kind, ov.Connections)
	}
	if ov.MemoryInuse != 1024 || ov.MemoryLimit != 4096 {
		t.Fatalf("memory = %d/%d", ov.MemoryInuse, ov.MemoryLimit)
	}
}

func TestOverviewFallsBackToAllStats(t *testing.T) {
	fake, addr := startFake(t)
	fake.mu.Lock()
	fake.inboundUp = 0
	fake.inboundDown = 0
	fake.mu.Unlock()
	ov, err := newTestAdapter(t, addr).Overview(context.Background())
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	// 无 inbound 计数时回退全部（outbound 5000 + user 0；user 未设置时为 0）。
	if ov.UpTotal != 5000 || ov.DownTotal != 6000 {
		t.Fatalf("fallback totals = %d/%d, want 5000/6000", ov.UpTotal, ov.DownTotal)
	}
}

func TestTrafficStreamDelta(t *testing.T) {
	fake, addr := startFake(t)
	a := newTestAdapter(t, addr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := a.TrafficStream(ctx)
	if err != nil {
		t.Fatalf("TrafficStream: %v", err)
	}
	fake.mu.Lock()
	fake.inboundUp += 300
	fake.inboundDown += 400
	fake.mu.Unlock()
	select {
	case tr := <-ch:
		if tr.Up != 300 || tr.Down != 400 {
			t.Fatalf("delta = %d/%d, want 300/400", tr.Up, tr.Down)
		}
		if tr.UpTotal != 1300 || tr.DownTotal != 2400 {
			t.Fatalf("totals = %d/%d, want 1300/2400", tr.UpTotal, tr.DownTotal)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("等待流量采样超时")
	}
}

func TestUnsupportedCapabilities(t *testing.T) {
	_, addr := startFake(t)
	a := newTestAdapter(t, addr)
	ctx := context.Background()
	if _, err := a.Connections(ctx); !errors.Is(err, core.ErrUnsupported) {
		t.Fatalf("Connections err = %v", err)
	}
	if _, err := a.ConnectionsStream(ctx, time.Second); !errors.Is(err, core.ErrUnsupported) {
		t.Fatalf("ConnectionsStream err = %v", err)
	}
	if _, err := a.Proxies(ctx); !errors.Is(err, core.ErrUnsupported) {
		t.Fatalf("Proxies err = %v", err)
	}
	if _, err := a.Rules(ctx); !errors.Is(err, core.ErrUnsupported) {
		t.Fatalf("Rules err = %v", err)
	}
	if _, err := a.LogsStream(ctx, "info"); !errors.Is(err, core.ErrUnsupported) {
		t.Fatalf("LogsStream err = %v", err)
	}
}

func TestRawConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"log":{"loglevel":"warning"},"inbounds":[{"tag":"socks"}]}`), 0o600); err != nil {
		t.Fatalf("写入: %v", err)
	}
	a := newTestAdapter(t, "127.0.0.1:1")
	a.configPath = path
	doc, err := a.RawConfig(context.Background())
	if err != nil {
		t.Fatalf("RawConfig: %v", err)
	}
	if doc["inbounds"] == nil {
		t.Fatalf("RawConfig 缺少 inbounds: %+v", doc)
	}
	missing := newTestAdapter(t, "127.0.0.1:1")
	if _, err := missing.RawConfig(context.Background()); !errors.Is(err, core.ErrUnsupported) {
		t.Fatalf("无路径 RawConfig err = %v", err)
	}
}

func TestMetaWithBinary(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "xray-stub")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho 'Xray 25.9.1 custom'\n"), 0o700); err != nil {
		t.Fatalf("写入 stub: %v", err)
	}
	_, addr := startFake(t)
	a, err := New(Options{APIAddr: addr, Binary: script, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	meta, err := a.Meta(context.Background())
	if err != nil {
		t.Fatalf("Meta: %v", err)
	}
	if meta.Version != "Xray 25.9.1 custom" || meta.Kind != "xray" {
		t.Fatalf("meta = %+v", meta)
	}
}

func TestMetaBinaryMissing(t *testing.T) {
	a := newTestAdapter(t, "127.0.0.1:1")
	a.binary = "/nonexistent/xray"
	meta, err := a.Meta(context.Background())
	if err != nil {
		t.Fatalf("Meta: %v", err)
	}
	if meta.Version == "" || !strings.Contains(meta.Version, "xray") {
		t.Fatalf("占位版本 = %q", meta.Version)
	}
}

func TestNewDefaultAddr(t *testing.T) {
	a, err := New(Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	if a.apiAddr != DefaultAPIAddr {
		t.Fatalf("apiAddr = %q, want %q", a.apiAddr, DefaultAPIAddr)
	}
}

func TestTrafficStreamQueryError(t *testing.T) {
	// 没有服务端时，建立流量流应立即报错（而不是静默空流）。
	a, err := New(Options{APIAddr: "127.0.0.1:1", Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if _, err := a.TrafficStream(ctx); err == nil {
		t.Fatal("期望 TrafficStream 报错")
	}
}

func TestMemoryStream(t *testing.T) {
	_, addr := startFake(t)
	a := newTestAdapter(t, addr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := a.MemoryStream(ctx)
	if err != nil {
		t.Fatalf("MemoryStream: %v", err)
	}
	select {
	case m := <-ch:
		if m.Inuse != 1024 || m.Limit != 4096 {
			t.Fatalf("memory = %+v", m)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("等待内存采样超时")
	}
}

func TestTagStats(t *testing.T) {
	fake, addr := startFake(t)
	fake.userUp, fake.userDown = 7, 9
	a := newTestAdapter(t, addr)
	tags, err := a.TagStats(context.Background())
	if err != nil {
		t.Fatalf("TagStats: %v", err)
	}
	if len(tags) != 3 {
		t.Fatalf("标签数量 = %d，期望 3: %+v", len(tags), tags)
	}
	want := map[string][2]int64{
		"inbound>>>node-a":  {1000, 2000},
		"outbound>>>node-a": {5000, 6000},
		"user>>>user1":      {7, 9},
	}
	for _, tag := range tags {
		key := tag.Kind + ">>>" + tag.Tag
		w, ok := want[key]
		if !ok {
			t.Fatalf("意外标签 %s", key)
		}
		if tag.Up != w[0] || tag.Down != w[1] {
			t.Fatalf("标签 %s 流量 = %d/%d，期望 %d/%d", key, tag.Up, tag.Down, w[0], w[1])
		}
	}
}

func TestProbe(t *testing.T) {
	_, addr := startFake(t)
	if err := Probe(context.Background(), addr); err != nil {
		t.Fatalf("Probe(可用): %v", err)
	}
	if err := Probe(context.Background(), "127.0.0.1:1"); err == nil {
		t.Fatalf("Probe(不可用) 期望报错")
	}
}
