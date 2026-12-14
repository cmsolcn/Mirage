package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/mock"
)

func benchHandler(conns int) *Server {
	core := mock.NewWithOptions(mock.Options{Connections: conns})
	return New(Options{Core: core, ConnectionsInterval: time.Second})
}

// BenchmarkListConnections5000 测量 5k 连接列表的端到端 HTTP 处理（mock 内核）。
func BenchmarkListConnections5000(b *testing.B) {
	srv := benchHandler(5000)
	h := srv.Handler()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		name := httptest.NewRequest("GET", "/api/v1/connections", nil)
		h.ServeHTTP(rec, name)
		if rec.Code != 200 {
			b.Fatalf("status %d", rec.Code)
		}
	}
}

// BenchmarkListConnections5000Filtered 测量带 search/limit 的过滤路径。
func BenchmarkListConnections5000Filtered(b *testing.B) {
	srv := benchHandler(5000)
	h := srv.Handler()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/connections?search=github&limit=100", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			b.Fatalf("status %d", rec.Code)
		}
	}
}

// BenchmarkOverview5000 测量总览聚合。
func BenchmarkOverview5000(b *testing.B) {
	srv := benchHandler(5000)
	h := srv.Handler()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/overview", nil))
		if rec.Code != 200 {
			b.Fatalf("status %d", rec.Code)
		}
	}
}

// BenchmarkEncodeConnections5000 单独测量序列化成本（15.5k 连接字段规模的近似）。
func BenchmarkEncodeConnections5000(b *testing.B) {
	core := mock.NewWithOptions(mock.Options{Connections: 5000})
	conns, err := core.Connections(nil)
	if err != nil {
		b.Fatalf("Connections: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := json.Marshal(conns); err != nil {
			b.Fatalf("Marshal: %v", err)
		}
	}
}
