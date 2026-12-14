package mihomo

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

// controlStub 记录控制请求并返回固定结果。
type controlStub struct {
	method string
	path   string
	query  string
	body   string
	authOK bool
	status int
	resp   string
}

func newControlServer(t *testing.T, secret string, stubs map[string]*controlStub) (*httptest.Server, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		seen = append(seen, key)
		stub, ok := stubs[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		stub.method, stub.path = r.Method, r.URL.Path
		stub.query = r.URL.RawQuery
		stub.authOK = secret == "" || r.Header.Get("Authorization") == "Bearer "+secret
		raw, _ := io.ReadAll(r.Body)
		stub.body = string(raw)
		if !stub.authOK {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"unauthorized"}`))
			return
		}
		status := stub.status
		if status == 0 {
			status = http.StatusNoContent
		}
		w.WriteHeader(status)
		if stub.resp != "" {
			_, _ = w.Write([]byte(stub.resp))
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

// mustNew 创建适配器并断言成功。
func mustNew(t *testing.T, opts Options) *Adapter {
	t.Helper()
	a, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return a
}

func TestCloseConnection(t *testing.T) {
	stub := &controlStub{}
	srv, seen := newControlServer(t, "s3cret", map[string]*controlStub{
		"DELETE /connections/abc": stub,
	})
	a := mustNew(t, Options{Controller: srv.URL, Secret: "s3cret"})
	if err := a.CloseConnection(context.Background(), "abc"); err != nil {
		t.Fatalf("CloseConnection: %v", err)
	}
	if !stub.authOK {
		t.Error("请求缺少 Bearer token")
	}
	if len(*seen) != 1 || (*seen)[0] != "DELETE /connections/abc" {
		t.Errorf("请求记录 = %v", *seen)
	}
}

func TestCloseAllConnections(t *testing.T) {
	stub := &controlStub{}
	srv, _ := newControlServer(t, "", map[string]*controlStub{"DELETE /connections": stub})
	if err := mustNew(t, Options{Controller: srv.URL}).CloseAllConnections(context.Background()); err != nil {
		t.Fatalf("CloseAllConnections: %v", err)
	}
}

func TestSelectProxy(t *testing.T) {
	stub := &controlStub{}
	srv, _ := newControlServer(t, "k", map[string]*controlStub{"PUT /proxies/PROXY": stub})
	a := mustNew(t, Options{Controller: srv.URL, Secret: "k"})
	if err := a.SelectProxy(context.Background(), "PROXY", "node-b"); err != nil {
		t.Fatalf("SelectProxy: %v", err)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(stub.body), &body); err != nil {
		t.Fatalf("请求体不是 JSON: %q", stub.body)
	}
	if body["name"] != "node-b" {
		t.Errorf("请求体 name = %q，期望 node-b", body["name"])
	}
}

func TestTestDelay(t *testing.T) {
	stub := &controlStub{resp: `{"delay":87}`, status: http.StatusOK}
	srv, _ := newControlServer(t, "", map[string]*controlStub{
		"GET /proxies/node-a/delay": stub,
	})
	a := mustNew(t, Options{Controller: srv.URL})
	delay, err := a.TestDelay(context.Background(), "node-a", "https://example.com/generate_204", 3*time.Second)
	if err != nil {
		t.Fatalf("TestDelay: %v", err)
	}
	if delay != 87 {
		t.Errorf("delay = %d，期望 87", delay)
	}
	if !strings.Contains(stub.query, "url=https%3A%2F%2Fexample.com") || !strings.Contains(stub.query, "timeout=3000") {
		t.Errorf("query = %q，期望包含 url 与 timeout=3000", stub.query)
	}
}

func TestProviders(t *testing.T) {
	resp := `{"providers":{"b":{"name":"b-prov","type":"Proxy","vehicleType":"HTTP","updatedAt":"2026-12-14T01:00:00Z","proxies":[{"name":"n1"},{"name":"n2"}]},"a":{"name":"a-prov","type":"Proxy","vehicleType":"File","proxies":[]}}}`
	stub := &controlStub{resp: resp, status: http.StatusOK}
	srv, _ := newControlServer(t, "", map[string]*controlStub{"GET /providers/proxies": stub})
	providers, err := mustNew(t, Options{Controller: srv.URL}).Providers(context.Background())
	if err != nil {
		t.Fatalf("Providers: %v", err)
	}
	if len(providers) != 2 || providers[0].Name != "a-prov" || providers[1].ProxyCount != 2 {
		t.Errorf("providers = %+v，期望按名排序且统计正确", providers)
	}
}

func TestProviderUpdateAndHealthcheck(t *testing.T) {
	ups := &controlStub{}
	hs := &controlStub{}
	srv, _ := newControlServer(t, "", map[string]*controlStub{
		"PUT /providers/proxies/mock-sub":             ups,
		"GET /providers/proxies/mock-sub/healthcheck": hs,
	})
	a := mustNew(t, Options{Controller: srv.URL})
	if err := a.UpdateProvider(context.Background(), "mock-sub"); err != nil {
		t.Fatalf("UpdateProvider: %v", err)
	}
	if err := a.HealthCheckProvider(context.Background(), "mock-sub"); err != nil {
		t.Fatalf("HealthCheckProvider: %v", err)
	}
}

func TestSetRulesDisabled(t *testing.T) {
	stub := &controlStub{}
	srv, _ := newControlServer(t, "", map[string]*controlStub{"PATCH /rules/disable": stub})
	a := mustNew(t, Options{Controller: srv.URL})
	if err := a.SetRulesDisabled(context.Background(), map[int]bool{0: true, 2: false}); err != nil {
		t.Fatalf("SetRulesDisabled: %v", err)
	}
	var body map[string]bool
	if err := json.Unmarshal([]byte(stub.body), &body); err != nil {
		t.Fatalf("请求体不是 JSON: %q", stub.body)
	}
	if body["0"] != true || body["2"] != false {
		t.Errorf("请求体 = %v", body)
	}
}

func TestSetLogLevel(t *testing.T) {
	stub := &controlStub{}
	srv, _ := newControlServer(t, "", map[string]*controlStub{"PATCH /configs": stub})
	a := mustNew(t, Options{Controller: srv.URL})
	if err := a.SetLogLevel(context.Background(), "debug"); err != nil {
		t.Fatalf("SetLogLevel: %v", err)
	}
	if !strings.Contains(stub.body, `"log-level":"debug"`) {
		t.Errorf("请求体 = %q", stub.body)
	}
	if err := a.SetLogLevel(context.Background(), "bogus"); err == nil {
		t.Error("非法级别期望本地报错，得到 nil")
	}
}

func TestControlHTTPError(t *testing.T) {
	stub := &controlStub{status: http.StatusBadRequest, resp: `{"message":"bad request"}`}
	srv, _ := newControlServer(t, "", map[string]*controlStub{"DELETE /connections": stub})
	err := mustNew(t, Options{Controller: srv.URL}).CloseAllConnections(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTP 400") {
		t.Fatalf("期望包含 HTTP 400 的错误，得到 %v", err)
	}
}

func TestControlUnsupportedCoreTypes(t *testing.T) {
	var _ core.Controller = (*Adapter)(nil)
	var _ core.ProviderReader = (*Adapter)(nil)
}
