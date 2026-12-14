package mihomo

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

// TestAdapterProviderDetail 覆盖 provider 详情（含节点与延迟历史）。
func TestAdapterProviderDetail(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /providers/proxies/mock-sub", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"name":"mock-sub","type":"Proxy","vehicleType":"HTTP","testUrl":"https://www.gstatic.com/generate_204","updatedAt":"2026-12-14T16:00:00+08:00","proxies":[
			{"name":"node-a","type":"Vless","alive":true,"delay":42,"history":[{"time":"2026-12-14T16:00:00+08:00","delay":42}]},
			{"name":"node-b","type":"Vless","alive":false,"delay":0}
		]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	adapter := mustNew(t, Options{Controller: srv.URL})
	detail, err := adapter.ProviderDetail(context.Background(), "mock-sub")
	if err != nil {
		t.Fatalf("ProviderDetail: %v", err)
	}
	if detail.Name != "mock-sub" || detail.VehicleType != "HTTP" || len(detail.Proxies) != 2 {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if detail.Proxies[0].Name != "node-a" || !detail.Proxies[0].Alive || detail.Proxies[0].Delay != 42 || len(detail.Proxies[0].History) != 1 {
		t.Fatalf("unexpected proxy[0]: %+v", detail.Proxies[0])
	}
	if detail.Proxies[1].Alive {
		t.Fatalf("proxy[1] should be dead: %+v", detail.Proxies[1])
	}
	if _, err := adapter.ProviderDetail(context.Background(), " "); err == nil {
		t.Fatal("empty provider name should fail")
	}
}

// TestAdapterNewControlEndpoints 覆盖 P8.6 新增能力：分组测速、运行配置、缓存刷新、规则 provider。
func TestAdapterNewControlEndpoints(t *testing.T) {
	var patchBody map[string]any
	var updatedRuleProvider string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /rules", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"rules":[
			{"index":0,"type":"GeoIP","payload":"CN","proxy":"DIRECT","extra":{"disabled":false,"hitCount":42,"hitAt":"2026-12-14T16:00:00+08:00","missCount":3}},
			{"index":1,"type":"Match","proxy":"PROXY","extra":{"disabled":true,"hitCount":7}}
		]}`))
	})
	mux.HandleFunc("GET /group/{name}/delay", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]int{"DIRECT": 12, "node-a": 42})
	})
	mux.HandleFunc("PATCH /configs", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &patchBody)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /cache/fakeip/flush", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /cache/dns/flush", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /providers/rules", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"providers":{"geosite-cn":{"name":"geosite-cn","type":"Rule","vehicleType":"HTTP","behavior":"domain","format":"yaml","ruleCount":1200,"updatedAt":"2026-12-14T16:00:00+08:00"}}}`))
	})
	mux.HandleFunc("PUT /providers/rules/{name}", func(w http.ResponseWriter, r *http.Request) {
		updatedRuleProvider = r.PathValue("name")
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	a := mustNew(t, Options{Controller: srv.URL})
	ctx := context.Background()

	rules, err := a.Rules(ctx)
	if err != nil {
		t.Fatalf("Rules: %v", err)
	}
	if len(rules) != 2 || rules[0].HitCount != 42 || rules[1].Disabled != true {
		t.Errorf("规则命中统计解析错误: %+v", rules)
	}

	delays, err := a.TestGroupDelay(ctx, "PROXY", "", 3*time.Second)
	if err != nil {
		t.Fatalf("TestGroupDelay: %v", err)
	}
	if delays["DIRECT"] != 12 {
		t.Errorf("分组测速结果 = %v", delays)
	}

	if err := a.PatchConfig(ctx, map[string]any{"mode": "global", "mixed-port": 17891}); err != nil {
		t.Fatalf("PatchConfig: %v", err)
	}
	if patchBody["mode"] != "global" {
		t.Errorf("PATCH 请求体 = %v", patchBody)
	}

	if err := a.FlushFakeIP(ctx); err != nil {
		t.Fatalf("FlushFakeIP: %v", err)
	}
	if err := a.FlushDNSCache(ctx); err != nil {
		t.Fatalf("FlushDNSCache: %v", err)
	}

	providers, err := a.RuleProviders(ctx)
	if err != nil {
		t.Fatalf("RuleProviders: %v", err)
	}
	if len(providers) != 1 || providers[0].RuleCount != 1200 {
		t.Errorf("规则 provider 解析错误: %+v", providers)
	}
	if err := a.UpdateRuleProvider(ctx, "geosite-cn"); err != nil {
		t.Fatalf("UpdateRuleProvider: %v", err)
	}
	if updatedRuleProvider != "geosite-cn" {
		t.Errorf("更新请求路径 = %q", updatedRuleProvider)
	}
}

// 编译期断言：新增方法属于 Controller/RuleProviderReader。
var _ = func() bool {
	var c core.Controller = (*Adapter)(nil)
	var r core.RuleProviderReader = (*Adapter)(nil)
	_ = c
	_ = r
	return true
}
