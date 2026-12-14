package mihomo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// dnsServer 搭建模拟 /dns/query 的假 controller（P14）。
func dnsServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/dns/query", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer s" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		name := r.URL.Query().Get("name")
		qtype := r.URL.Query().Get("type")
		w.Header().Set("Content-Type", "application/json")
		switch name {
		case "example.com":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Status": 0,
				"Answer": []any{
					map[string]any{"name": "example.com.", "type": 1, "TTL": 172, "data": "203.0.113.10"},
					map[string]any{"name": "example.com.", "type": 1, "TTL": 172, "data": "203.0.113.11"},
				},
			})
		case "nxdomain.invalid":
			_ = json.NewEncoder(w).Encode(map[string]any{"Status": 3, "Answer": []any{}})
		case "unknown-type.example":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Status": 0,
				"Answer": []any{map[string]any{"name": "unknown-type.example.", "type": 99, "TTL": 60, "data": "x"}},
			})
		case "bind-error.example":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"invalid name"}`))
		case "empty-answer.example":
			_ = json.NewEncoder(w).Encode(map[string]any{"Status": 0})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"Status": 0, "Answer": []any{}})
		}
		_ = qtype
	})
	return httptest.NewServer(mux)
}

func newDNSAdapter(t *testing.T, srv *httptest.Server) *Adapter {
	t.Helper()
	a, err := New(Options{Controller: srv.URL, Secret: "s", Timeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return a
}

func TestDNSQueryMapsAnswers(t *testing.T) {
	srv := dnsServer(t)
	defer srv.Close()
	a := newDNSAdapter(t, srv)

	res, err := a.DNSQuery(context.Background(), "example.com", "a")
	if err != nil {
		t.Fatalf("DNSQuery: %v", err)
	}
	if res.Status != 0 || res.RCode != "NOERROR" {
		t.Fatalf("status/rcode = %d/%s, want 0/NOERROR", res.Status, res.RCode)
	}
	if len(res.Answers) != 2 {
		t.Fatalf("answers = %d, want 2", len(res.Answers))
	}
	if a0 := res.Answers[0]; a0.Name != "example.com." || a0.Type != "A" || a0.TTL != 172 || a0.Data != "203.0.113.10" {
		t.Fatalf("answer[0] = %+v", a0)
	}
}

func TestDNSQueryNXDomain(t *testing.T) {
	srv := dnsServer(t)
	defer srv.Close()
	a := newDNSAdapter(t, srv)

	res, err := a.DNSQuery(context.Background(), "nxdomain.invalid", "A")
	if err != nil {
		t.Fatalf("DNSQuery: %v", err)
	}
	if res.Status != 3 || res.RCode != "NXDOMAIN" {
		t.Fatalf("status/rcode = %d/%s, want 3/NXDOMAIN", res.Status, res.RCode)
	}
	if len(res.Answers) != 0 {
		t.Fatalf("answers = %d, want 0", len(res.Answers))
	}
}

func TestDNSQueryUnknownTypeMapping(t *testing.T) {
	srv := dnsServer(t)
	defer srv.Close()
	a := newDNSAdapter(t, srv)

	res, err := a.DNSQuery(context.Background(), "unknown-type.example", "A")
	if err != nil {
		t.Fatalf("DNSQuery: %v", err)
	}
	if len(res.Answers) != 1 || res.Answers[0].Type != "TYPE99" {
		t.Fatalf("answers = %+v, want TYPE99", res.Answers)
	}
}

func TestDNSQueryRejectsUnsupportedType(t *testing.T) {
	srv := dnsServer(t)
	defer srv.Close()
	a := newDNSAdapter(t, srv)

	if _, err := a.DNSQuery(context.Background(), "example.com", "ANY"); err == nil || !strings.Contains(err.Error(), "不支持的查询类型") {
		t.Fatalf("err = %v, want unsupported type", err)
	}
}

func TestDNSQueryUpstreamError(t *testing.T) {
	srv := dnsServer(t)
	defer srv.Close()
	a := newDNSAdapter(t, srv)

	if _, err := a.DNSQuery(context.Background(), "bind-error.example", "A"); err == nil || !strings.Contains(err.Error(), "HTTP 400") {
		t.Fatalf("err = %v, want HTTP 400", err)
	}
}

func TestDNSQueryEmptyAnswerIsNonNil(t *testing.T) {
	srv := dnsServer(t)
	defer srv.Close()
	a := newDNSAdapter(t, srv)

	res, err := a.DNSQuery(context.Background(), "empty-answer.example", "A")
	if err != nil {
		t.Fatalf("DNSQuery: %v", err)
	}
	if res.Answers == nil || len(res.Answers) != 0 {
		t.Fatalf("answers = %#v, want empty non-nil", res.Answers)
	}
}
