// Package server 是面板的 HTTP/SSE 层：读取 core.Core、广播事件、提供只读 API。
//
// P0 只提供只读接口与静态资源；鉴权在 P6 接入（默认仅监听本机，design D12）。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
	"github.com/cmsolcn/mirage/internal/panel/hub"
	"github.com/cmsolcn/mirage/internal/panel/webui"
)

// Options 是 server 构造参数。
type Options struct {
	Core                core.Core
	Title               string
	Logger              *slog.Logger
	ConnectionsInterval time.Duration
}

// Server 持有核心连接与广播器。
type Server struct {
	core   core.Core
	title  string
	logger *slog.Logger
	web    http.Handler

	traffic *hub.Hub[core.Traffic]
	memory  *hub.Hub[core.Memory]
	conns   *hub.Hub[[]core.Connection]
	logs    *hub.Hub[core.LogEntry]

	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
}

// New 创建 server。
func New(opts Options) *Server {
	if opts.ConnectionsInterval <= 0 {
		opts.ConnectionsInterval = time.Second
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Server{
		core:    opts.Core,
		title:   opts.Title,
		logger:  opts.Logger,
		web:     webui.Handler(),
		traffic: hub.New[core.Traffic](4),
		memory:  hub.New[core.Memory](4),
		conns:   hub.New[[]core.Connection](4),
		logs:    hub.New[core.LogEntry](16),
	}
}

// Handler 返回路由。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/meta", s.handleMeta)
	mux.HandleFunc("GET /api/v1/overview", s.handleOverview)
	mux.HandleFunc("GET /api/v1/connections", s.handleConnections)
	mux.HandleFunc("GET /api/v1/proxies", s.handleProxies)
	mux.HandleFunc("GET /api/v1/rules", s.handleRules)
	mux.HandleFunc("GET /api/v1/config", s.handleConfig)
	mux.HandleFunc("GET /api/v1/events", s.handleEvents)
	mux.Handle("/", s.web)
	return mux
}

// Start 启动上游流读取 goroutine。
func (s *Server) Start(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return
	}
	s.ctx, s.cancel = context.WithCancel(ctx)
	go s.pumpTraffic()
	go s.pumpMemory()
	go s.pumpConnections()
	go s.pumpLogs()
}

// Close 停止上游流读取。
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *Server) pumpTraffic() {
	ch, err := s.core.TrafficStream(s.ctx)
	if err != nil {
		s.logger.Debug("内核不支持流量流", "error", err)
		return
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case v, ok := <-ch:
			if !ok {
				return
			}
			s.traffic.Publish(v)
		}
	}
}

func (s *Server) pumpMemory() {
	ch, err := s.core.MemoryStream(s.ctx)
	if err != nil {
		s.logger.Debug("内核不支持内存流", "error", err)
		return
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case v, ok := <-ch:
			if !ok {
				return
			}
			s.memory.Publish(v)
		}
	}
}

func (s *Server) pumpConnections() {
	ch, err := s.core.ConnectionsStream(s.ctx, time.Second)
	if err != nil {
		s.logger.Debug("内核不支持连接流", "error", err)
		return
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case v, ok := <-ch:
			if !ok {
				return
			}
			s.conns.Publish(v)
		}
	}
}

func (s *Server) pumpLogs() {
	ch, err := s.core.LogsStream(s.ctx, "info")
	if err != nil {
		s.logger.Debug("内核不支持日志流", "error", err)
		return
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case v, ok := <-ch:
			if !ok {
				return
			}
			s.logs.Publish(v)
			s.logger.Debug("内核日志", "level", v.Level, "message", v.Message)
		}
	}
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	meta, err := s.core.Meta(r.Context())
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, meta)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := s.core.Overview(r.Context())
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, overview)
}

func (s *Server) handleConnections(w http.ResponseWriter, r *http.Request) {
	conns, err := s.core.Connections(r.Context())
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": conns})
}

func (s *Server) handleProxies(w http.ResponseWriter, r *http.Request) {
	proxies, err := s.core.Proxies(r.Context())
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"proxies": proxies})
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.core.Rules(r.Context())
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.core.RawConfig(r.Context())
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, maskConfig(cfg))
}

// handleEvents 是统一 SSE 通道：traffic/memory/connections/logs + 15s 心跳。
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	ctx := r.Context()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	traffic := s.traffic.Subscribe(ctx)
	defer traffic.Close()
	memory := s.memory.Subscribe(ctx)
	defer memory.Close()
	conns := s.conns.Subscribe(ctx)
	defer conns.Close()
	logs := s.logs.Subscribe(ctx)
	defer logs.Close()

	fmt.Fprint(w, "retry: 3000\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case v := <-traffic.C():
			if !sse(w, flusher, "traffic", v) {
				return
			}
		case v := <-memory.C():
			if !sse(w, flusher, "memory", v) {
				return
			}
		case v := <-conns.C():
			if !sse(w, flusher, "connections", map[string]any{"connections": v}) {
				return
			}
		case v := <-logs.C():
			if !sse(w, flusher, "log", v) {
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func sse(w http.ResponseWriter, f http.Flusher, event string, data any) bool {
	b, err := json.Marshal(data)
	if err != nil {
		return false
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b); err != nil {
		return false
	}
	f.Flush()
	return true
}

func (s *Server) writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if err == core.ErrUnsupported {
		status = http.StatusNotImplemented
	}
	s.logger.Debug("面板 API 错误", "error", err)
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}

var sensitiveKeys = map[string]bool{
	"secret":      true,
	"password":    true,
	"private-key": true,
	"private_key": true,
}

func maskConfig(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if sensitiveKeys[strings.ToLower(k)] {
				out[k] = "***"
				continue
			}
			out[k] = maskConfig(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = maskConfig(val)
		}
		return out
	default:
		return v
	}
}
