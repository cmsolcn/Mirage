package mihomo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

// fakeController 模拟 mihomo 的只读接口。
func fakeController(t *testing.T, secret string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	checkAuth := func(w http.ResponseWriter, r *http.Request) bool {
		if secret != "" && r.Header.Get("Authorization") != "Bearer "+secret {
			w.WriteHeader(http.StatusUnauthorized)
			return false
		}
		return true
	}
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		if !checkAuth(w, r) {
			return
		}
		writeJSON(w, map[string]any{"meta": true, "version": "v1.19.34-test"})
	})
	mux.HandleFunc("/configs", func(w http.ResponseWriter, r *http.Request) {
		if !checkAuth(w, r) {
			return
		}
		writeJSON(w, map[string]any{"mode": "rule", "mixed-port": 7890, "secret": "x"})
	})
	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
		if !checkAuth(w, r) {
			return
		}
		writeJSON(w, map[string]any{
			"downloadTotal": 1024, "uploadTotal": 512, "memory": 4096,
			"connections": []any{map[string]any{
				"id": "c1", "upload": 10, "download": 20,
				"start":  "2026-12-14T10:00:00.123456789+08:00",
				"chains": []string{"PROXY", "自动"},
				"rule":   "Match", "rulePayload": "",
				"metadata": map[string]any{
					"network": "tcp", "type": "HTTPS", "host": "example.com",
					"sourceIP": "127.0.0.1", "sourcePort": "41000",
					"destinationIP": "93.184.216.34", "destinationPort": "443",
					"inboundName": "mixed-in", "processPath": "/usr/bin/curl",
				},
			}},
		})
	})
	mux.HandleFunc("/proxies", func(w http.ResponseWriter, r *http.Request) {
		if !checkAuth(w, r) {
			return
		}
		writeJSON(w, map[string]any{"proxies": map[string]any{
			"PROXY":  map[string]any{"type": "Selector", "now": "自动", "alive": true, "all": []string{"自动", "node-a"}},
			"自动":     map[string]any{"type": "URLTest", "now": "node-a", "alive": true, "all": []string{"node-a"}, "history": []any{map[string]any{"time": "2026-12-14T10:00:00Z", "delay": 120}}},
			"node-a": map[string]any{"type": "Vless", "alive": true, "history": []any{map[string]any{"time": "2026-12-14T10:00:00Z", "delay": 120}}},
		}})
	})
	mux.HandleFunc("/rules", func(w http.ResponseWriter, r *http.Request) {
		if !checkAuth(w, r) {
			return
		}
		writeJSON(w, map[string]any{"rules": []any{
			map[string]any{"type": "GeoIP", "payload": "CN", "proxy": "DIRECT"},
			map[string]any{"type": "Match", "payload": "", "proxy": "PROXY"},
		}})
	})
	mux.HandleFunc("/traffic", func(w http.ResponseWriter, r *http.Request) {
		if !checkAuth(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		flusher := w.(http.Flusher)
		for i := 0; i < 2; i++ {
			_, _ = fmt.Fprintf(w, `{"up":%d,"down":%d,"upTotal":%d,"downTotal":%d}`+"\n", i, i*2, 100+i, 200+i*2)
			flusher.Flush()
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newAdapter(t *testing.T, base, secret string) *Adapter {
	t.Helper()
	ad, err := New(Options{Controller: base, Secret: secret, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = ad.Close() })
	return ad
}

func TestAdapterReadEndpoints(t *testing.T) {
	srv := fakeController(t, "s3cret")
	ad := newAdapter(t, srv.URL, "s3cret")
	ctx := context.Background()

	meta, err := ad.Meta(ctx)
	if err != nil || meta.Version != "v1.19.34-test" || meta.Kind != "mihomo" {
		t.Fatalf("Meta = %+v, %v", meta, err)
	}

	overview, err := ad.Overview(ctx)
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if overview.Mode != "rule" || overview.Connections != 1 || overview.UpTotal != 512 || overview.DownTotal != 1024 {
		t.Errorf("Overview = %+v", overview)
	}

	conns, err := ad.Connections(ctx)
	if err != nil || len(conns) != 1 {
		t.Fatalf("Connections = %+v, %v", conns, err)
	}
	if conns[0].Host != "example.com" || conns[0].DestinationIP != "93.184.216.34" || len(conns[0].Chains) != 2 {
		t.Errorf("连接字段映射错误: %+v", conns[0])
	}

	proxies, err := ad.Proxies(ctx)
	if err != nil || len(proxies) != 3 {
		t.Fatalf("Proxies = %+v, %v", proxies, err)
	}
	groups := 0
	for _, p := range proxies {
		if p.Group {
			groups++
		}
	}
	if groups != 2 {
		t.Errorf("分组数 = %d，期望 2（PROXY/自动）", groups)
	}
	for _, p := range proxies {
		if p.Group && p.Name == "PROXY" && (len(p.All) != 2 || p.All[0] != "自动" || p.All[1] != "node-a") {
			t.Errorf("PROXY.all = %v，期望 [自动 node-a]", p.All)
		}
	}

	rules, err := ad.Rules(ctx)
	if err != nil || len(rules) != 2 || rules[0].Type != "GeoIP" {
		t.Fatalf("Rules = %+v, %v", rules, err)
	}

	cfg, err := ad.RawConfig(ctx)
	if err != nil || cfg["mode"] != "rule" {
		t.Fatalf("RawConfig = %+v, %v", cfg, err)
	}
}

func TestAdapterTrafficStream(t *testing.T) {
	srv := fakeController(t, "")
	ad := newAdapter(t, srv.URL, "")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	ch, err := ad.TrafficStream(ctx)
	if err != nil {
		t.Fatalf("TrafficStream: %v", err)
	}
	var got []core.Traffic
	for v := range ch {
		got = append(got, v)
	}
	if len(got) != 2 {
		t.Fatalf("流量样本数 = %d，期望 2", len(got))
	}
	if got[1].Up != 1 || got[1].DownTotal != 202 {
		t.Errorf("样本解析错误: %+v", got[1])
	}
}

func TestAdapterUnauthorized(t *testing.T) {
	srv := fakeController(t, "s3cret")
	ad := newAdapter(t, srv.URL, "wrong")
	if _, err := ad.Meta(context.Background()); err == nil {
		t.Fatal("错误 secret 期望报错")
	}
}

func TestAdapterNewValidatesController(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("空 controller 期望报错")
	}
}
