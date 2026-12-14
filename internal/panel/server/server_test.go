package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
	"github.com/cmsolcn/mirage/internal/panel/mock"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	s := New(Options{Core: mock.New(), Title: "test", Logger: discardLogger()})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s.Start(ctx)
	t.Cleanup(s.Close)
	return s
}

func getJSON(t *testing.T, url string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("解析 %s: %v", url, err)
	}
	return resp.StatusCode, out
}

func TestReadOnlyAPI(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	code, meta := getJSON(t, ts.URL+"/api/v1/meta")
	if code != http.StatusOK || meta["kind"] != "mock" {
		t.Fatalf("meta: code=%d body=%v", code, meta)
	}

	code, overview := getJSON(t, ts.URL+"/api/v1/overview")
	if code != http.StatusOK {
		t.Fatalf("overview: code=%d", code)
	}
	if overview["connections"].(float64) != 2 {
		t.Errorf("overview.connections = %v，期望 2", overview["connections"])
	}

	code, conns := getJSON(t, ts.URL+"/api/v1/connections")
	if code != http.StatusOK {
		t.Fatalf("connections: code=%d", code)
	}
	list, _ := conns["connections"].([]any)
	if len(list) != 2 {
		t.Errorf("connections = %d，期望 2", len(list))
	}

	code, proxies := getJSON(t, ts.URL+"/api/v1/proxies")
	if code != http.StatusOK {
		t.Fatalf("proxies: code=%d", code)
	}
	if items, _ := proxies["proxies"].([]any); len(items) == 0 {
		t.Error("proxies 为空")
	}

	code, rules := getJSON(t, ts.URL+"/api/v1/rules")
	if code != http.StatusOK {
		t.Fatalf("rules: code=%d", code)
	}
	if items, _ := rules["rules"].([]any); len(items) != 2 {
		t.Errorf("rules = %d，期望 2", len(items))
	}
}

func TestConfigMasksSecrets(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	code, cfg := getJSON(t, ts.URL+"/api/v1/config")
	if code != http.StatusOK {
		t.Fatalf("config: code=%d", code)
	}
	if cfg["secret"] != "***" {
		t.Errorf("secret = %v，期望 ***", cfg["secret"])
	}
	b, _ := json.Marshal(cfg)
	if strings.Contains(string(b), "mock-secret") {
		t.Errorf("配置中泄露 secret: %s", b)
	}
}

func TestSSEEvents(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("SSE 连接: %v", err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q", ct)
	}

	scanner := bufio.NewScanner(resp.Body)
	sawTraffic := false
	for scanner.Scan() {
		line := scanner.Text()
		if line == "event: traffic" {
			sawTraffic = true
			continue
		}
		if sawTraffic {
			if !strings.HasPrefix(line, "data: ") {
				t.Fatalf("traffic 事件后缺少 data 行: %q", line)
			}
			var tr core.Traffic
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &tr); err != nil {
				t.Fatalf("traffic 数据非法: %v", err)
			}
			return
		}
	}
	t.Fatalf("未收到 traffic SSE 事件（scanner err = %v）", scanner.Err())
}

// countingCore 统计上游流建立次数（验证"单例上游流"约束）。
type countingCore struct {
	core.Core
	mu                                             sync.Mutex
	trafficCalls, memoryCalls, connCalls, logCalls int
}

func (c *countingCore) TrafficStream(ctx context.Context) (<-chan core.Traffic, error) {
	c.mu.Lock()
	c.trafficCalls++
	c.mu.Unlock()
	return c.Core.TrafficStream(ctx)
}

func (c *countingCore) MemoryStream(ctx context.Context) (<-chan core.Memory, error) {
	c.mu.Lock()
	c.memoryCalls++
	c.mu.Unlock()
	return c.Core.MemoryStream(ctx)
}

func (c *countingCore) ConnectionsStream(ctx context.Context, interval time.Duration) (<-chan []core.Connection, error) {
	c.mu.Lock()
	c.connCalls++
	c.mu.Unlock()
	return c.Core.ConnectionsStream(ctx, interval)
}

func (c *countingCore) LogsStream(ctx context.Context, level string) (<-chan core.LogEntry, error) {
	c.mu.Lock()
	c.logCalls++
	c.mu.Unlock()
	return c.Core.LogsStream(ctx, level)
}

func (c *countingCore) counts() (traffic, memory, conns, logs int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.trafficCalls, c.memoryCalls, c.connCalls, c.logCalls
}

// readSSEEvent 读取 SSE 直到出现指定事件名（或 ctx 超时）。
func readSSEEvent(t *testing.T, ctx context.Context, url, event string) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("构造 SSE 请求: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("连接 SSE: %v", err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "event: "+event {
			return
		}
	}
	if err := sc.Err(); err != nil && ctx.Err() == nil {
		t.Fatalf("读取 SSE: %v", err)
	}
}

func TestSingleUpstreamStream(t *testing.T) {
	counting := &countingCore{Core: mock.NewWithOptions(mock.Options{Connections: 3, Tick: 50 * time.Millisecond})}
	s := New(Options{Core: counting, Title: "test", Logger: discardLogger()})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	defer s.Close()
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// 两个并发 SSE 客户端：上游流仍应各只有一条。
	clientCtx, clientCancel := context.WithTimeout(ctx, 5*time.Second)
	defer clientCancel()
	done := make(chan struct{}, 2)
	for i := 0; i < 2; i++ {
		go func() {
			readSSEEvent(t, clientCtx, ts.URL+"/api/v1/events", "traffic")
			done <- struct{}{}
		}()
	}
	for i := 0; i < 2; i++ {
		<-done
	}

	traffic, memory, conns, logs := counting.counts()
	if traffic != 1 || memory != 1 || conns != 1 || logs != 1 {
		t.Errorf("上游流建立次数 traffic=%d memory=%d conns=%d logs=%d，期望各 1（多客户端不得放大上游流）",
			traffic, memory, conns, logs)
	}
}

func TestConnectionsFilter(t *testing.T) {
	s := New(Options{Core: mock.NewWithOptions(mock.Options{Connections: 5}), Title: "test", Logger: discardLogger()})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	code, body := getJSON(t, ts.URL+"/api/v1/connections?search=github&limit=1")
	if code != http.StatusOK {
		t.Fatalf("connections: code=%d", code)
	}
	list, _ := body["connections"].([]any)
	if len(list) != 1 {
		t.Fatalf("search+limit 后 connections = %d，期望 1", len(list))
	}
	conn, _ := list[0].(map[string]any)
	if !strings.Contains(strings.ToLower(conn["host"].(string)), "github") {
		t.Errorf("过滤结果 host = %v，期望包含 github", conn["host"])
	}
}

func TestLogsEndpoint(t *testing.T) {
	s := New(Options{Core: mock.New(), Title: "test", Logger: discardLogger()})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	for i := 0; i < 5; i++ {
		s.appendLog(core.LogEntry{Time: time.Now(), Level: "info", Message: "hello"})
	}
	s.appendLog(core.LogEntry{Time: time.Now(), Level: "error", Message: "boom"})

	code, body := getJSON(t, ts.URL+"/api/v1/logs")
	if code != http.StatusOK {
		t.Fatalf("logs: code=%d", code)
	}
	list, _ := body["logs"].([]any)
	if len(list) != 6 {
		t.Fatalf("logs = %d，期望 6", len(list))
	}

	code, body = getJSON(t, ts.URL+"/api/v1/logs?level=error")
	if code != http.StatusOK {
		t.Fatalf("logs level: code=%d", code)
	}
	list, _ = body["logs"].([]any)
	if len(list) != 1 {
		t.Fatalf("level=error logs = %d，期望 1", len(list))
	}

	code, body = getJSON(t, ts.URL+"/api/v1/logs?limit=2")
	if code != http.StatusOK {
		t.Fatalf("logs limit: code=%d", code)
	}
	list, _ = body["logs"].([]any)
	if len(list) != 2 {
		t.Fatalf("limit=2 logs = %d，期望 2", len(list))
	}
}

type fakeTagCore struct {
	core.Core
	tags []core.TagStat
}

func (f *fakeTagCore) TagStats(context.Context) ([]core.TagStat, error) {
	return f.tags, nil
}

func TestXrayTags(t *testing.T) {
	// 不支持标签统计的内核 → 501。
	srv := New(Options{Core: &countingCore{}, Title: "t"})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/xray/tags", nil))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("不支持时状态码 = %d，期望 501", rec.Code)
	}
	// 支持标签统计的内核 → 200 + tags。
	tagCore := &fakeTagCore{tags: []core.TagStat{
		{Kind: "inbound", Tag: "socks-in", Up: 10, Down: 20},
	}}
	srv2 := New(Options{Core: tagCore, Title: "t"})
	rec2 := httptest.NewRecorder()
	srv2.Handler().ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/v1/xray/tags", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("支持时状态码 = %d，期望 200", rec2.Code)
	}
	var body struct {
		Tags []core.TagStat `json:"tags"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析响应: %v", err)
	}
	if len(body.Tags) != 1 || body.Tags[0].Tag != "socks-in" {
		t.Fatalf("响应内容异常: %+v", body.Tags)
	}
}

// TestConnectionsEventPayload 校验 connections SSE 事件使用共享序列化负载，
// 且负载仍是 {"connections":[...]} 契约（P7 预算优化不得改变协议）。
func TestConnectionsEventPayload(t *testing.T) {
	mk := mock.NewWithOptions(mock.Options{Connections: 3, Tick: 50 * time.Millisecond})
	s := New(Options{Core: mk, Title: "test", Logger: discardLogger()})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.Start(ctx)
	defer s.Close()
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/events", nil)
	if err != nil {
		t.Fatalf("构造 SSE 请求: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("连接 SSE: %v", err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	seen := false
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "event: connections" {
			continue
		}
		if !sc.Scan() {
			break
		}
		data := strings.TrimPrefix(sc.Text(), "data: ")
		var payload struct {
			Connections []core.Connection `json:"connections"`
		}
		if err := json.Unmarshal([]byte(data), &payload); err != nil {
			t.Fatalf("connections 事件数据不是合法 JSON: %v", err)
		}
		if len(payload.Connections) != 3 {
			t.Fatalf("connections 事件应含 3 条，实际 %d", len(payload.Connections))
		}
		seen = true
		break
	}
	if !seen {
		t.Fatal("未收到 connections SSE 事件")
	}
}
