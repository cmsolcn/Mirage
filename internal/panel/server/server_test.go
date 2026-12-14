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
