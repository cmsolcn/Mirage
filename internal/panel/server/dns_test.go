package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/panel/core"
	"github.com/cmsolcn/mirage/internal/panel/mock"
)

// newDNSServer 启动只读 DNS 测试用的 httptest 服务（P14）。
func newDNSServer(t *testing.T, c core.Core) *httptest.Server {
	t.Helper()
	s := New(Options{Core: c, Title: "test", Logger: discardLogger()})
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func TestDNSQueryMockSuccess(t *testing.T) {
	ts := newDNSServer(t, mock.New())
	resp, err := http.Get(ts.URL + "/api/v1/dns/query?name=example.com&type=A")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body dnsQueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Name != "example.com" || body.Type != "A" || body.RCode != "NOERROR" || body.Status != 0 {
		t.Fatalf("body = %+v", body)
	}
	if len(body.Answers) != 2 || body.Answers[0].Data != "203.0.113.10" || body.Answers[0].Type != "A" {
		t.Fatalf("answers = %+v", body.Answers)
	}
}

func TestDNSQueryMockNXDomain(t *testing.T) {
	ts := newDNSServer(t, mock.New())
	resp, err := http.Get(ts.URL + "/api/v1/dns/query?name=nxdomain.invalid")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body dnsQueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.RCode != "NXDOMAIN" || body.Status != 3 || body.Type != "A" {
		t.Fatalf("body = %+v", body)
	}
	if body.Answers == nil || len(body.Answers) != 0 {
		t.Fatalf("answers = %#v, want empty non-nil", body.Answers)
	}
}

func TestDNSQueryValidation(t *testing.T) {
	ts := newDNSServer(t, mock.New())
	cases := []struct {
		query string
		want  string
	}{
		{"?name=", "域名不能为空"},
		{"?name=bad%20name", "非法字符"},
		{"?name=" + strings.Repeat("a", 254), "过长"},
		{"?name=example.com&type=ANY", "不支持的查询类型"},
		{"?name=example.com&type=BOGUS", "不支持的查询类型"},
	}
	for _, tc := range cases {
		resp, err := http.Get(ts.URL + "/api/v1/dns/query" + tc.query)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.query, err)
		}
		var body map[string]string
		_ = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400", tc.query, resp.StatusCode)
		}
		if !strings.Contains(body["error"], tc.want) {
			t.Fatalf("%s: error = %q, want contains %q", tc.query, body["error"], tc.want)
		}
	}
}

// fakeNoDNSCore 只实现 core.Core（不实现 DNSTester），用于 501 降级测试。
type fakeNoDNSCore struct{ core.Core }

func TestDNSQueryUnsupported(t *testing.T) {
	ts := newDNSServer(t, fakeNoDNSCore{mock.New()})
	resp, err := http.Get(ts.URL + "/api/v1/dns/query?name=example.com")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501", resp.StatusCode)
	}
	var body map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if !strings.Contains(body["error"], "不支持 DNS 查询测试") {
		t.Fatalf("error = %q", body["error"])
	}
}

// fakeDNSErrorCore 模拟上游查询失败。
type fakeDNSErrorCore struct{ core.Core }

func (fakeDNSErrorCore) DNSQuery(context.Context, string, string) (*core.DNSResult, error) {
	return nil, errors.New("dns upstream down")
}

func TestDNSQueryUpstreamFailure(t *testing.T) {
	ts := newDNSServer(t, fakeDNSErrorCore{mock.New()})
	resp, err := http.Get(ts.URL + "/api/v1/dns/query?name=example.com")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
	var body map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if !strings.Contains(body["error"], "DNS 查询失败") || !strings.Contains(body["error"], "dns upstream down") {
		t.Fatalf("error = %q", body["error"])
	}
}
