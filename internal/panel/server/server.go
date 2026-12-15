// Package server 是面板的 HTTP/SSE 层：读取 core.Core、广播事件、提供只读 API。
//
// P0 只提供只读接口与静态资源；鉴权在 P6 接入（默认仅监听本机，design D12）。
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/audit"
	"github.com/cmsolcn/mirage/internal/panel/configstore"
	"github.com/cmsolcn/mirage/internal/panel/core"
	"github.com/cmsolcn/mirage/internal/panel/hub"
	"github.com/cmsolcn/mirage/internal/panel/profiles"
	"github.com/cmsolcn/mirage/internal/panel/syncview"
	"github.com/cmsolcn/mirage/internal/panel/webui"
)

// Options 是 server 构造参数。
type Options struct {
	Core                core.Core
	Title               string
	Logger              *slog.Logger
	ConnectionsInterval time.Duration
	// ConfigStore 是 P3 配置编辑仓库；nil 时配置编辑接口返回 501。
	ConfigStore configstore.Store
	// ProfileStore 是 P9 订阅档案仓库；nil 时订阅接口返回 501。
	ProfileStore profiles.Store
	// Panel 是面板自身构建/运行信息（设置页展示）；零值也可用。
	Panel PanelInfo
	// Sync 是同步器联动视图（O1）；nil 时 GET /api/v1/sync 返回 available=false、POST 返回 501。
	Sync *syncview.View
	// Audit 是写操作审计日志（O4/F5）；nil 时仅内存保留（不落盘）。
	Audit *audit.Log
	// ExtraNodesFile 是面板自动维护的额外节点文件（source.extra_proxies_file）；为空时禁用。
	// 手动订阅档案全部节点与远程档案导入节点会写入该文件并随同步合并进内核。
	ExtraNodesFile string
	// ExtraManifestFile 记录远程档案导入节点（默认与 ExtraNodesFile 同目录的 panel-extra-manifest.json）。
	ExtraManifestFile string
}

// PanelInfo 描述面板自身的构建与运行信息（设置/关于页展示，不含任何密钥）。
type PanelInfo struct {
	Version     string    `json:"version"`
	Commit      string    `json:"commit"`
	StartedAt   time.Time `json:"started_at"`
	AuthEnabled bool      `json:"auth_enabled"`
	TOTPEnabled bool      `json:"totp_enabled"`
}

// LogRingSize 是服务器保留的最近日志条数（供 GET /api/v1/logs 与页面回填）。
const LogRingSize = 500

// Server 持有核心连接与广播器。
type Server struct {
	core      core.Core
	title     string
	logger    *slog.Logger
	web       http.Handler
	config    configstore.Store
	profiles  profiles.Store
	panel     PanelInfo
	sync      *syncview.View
	audit     *audit.Log
	startedAt time.Time

	extraNodesFile    string
	extraManifestFile string
	extraMu           sync.Mutex

	traffic *hub.Hub[core.Traffic]
	memory  *hub.Hub[core.Memory]
	conns   *hub.Hub[[]byte]
	logs    *hub.Hub[core.LogEntry]

	logMu   sync.RWMutex
	logRing []core.LogEntry

	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc

	applyMu       sync.Mutex
	applyStage    string
	applyStarted  time.Time
	applyFinished bool
	applyErr      string
}

// New 创建 server。
func New(opts Options) *Server {
	if opts.ConnectionsInterval <= 0 {
		opts.ConnectionsInterval = time.Second
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	auditLog := opts.Audit
	if auditLog == nil {
		auditLog = audit.New("", opts.Logger)
	}
	extraManifest := opts.ExtraManifestFile
	if extraManifest == "" {
		extraManifest = defaultExtraManifestPath(opts.ExtraNodesFile)
	}
	s := &Server{
		core:      opts.Core,
		title:     opts.Title,
		logger:    opts.Logger,
		web:       webui.Handler(),
		config:    opts.ConfigStore,
		profiles:  opts.ProfileStore,
		panel:     opts.Panel,
		sync:      opts.Sync,
		audit:     auditLog,
		startedAt: time.Now(),
		traffic:   hub.New[core.Traffic](4),
		memory:    hub.New[core.Memory](4),
		conns:     hub.New[[]byte](1),
		logs:      hub.New[core.LogEntry](16),
		logRing:   make([]core.LogEntry, 0, LogRingSize),

		extraNodesFile:    opts.ExtraNodesFile,
		extraManifestFile: extraManifest,
	}
	if s.extraNodesFile != "" && s.profiles != nil {
		if err := s.rebuildExtraNodes(); err != nil {
			s.logger.Warn("初始化面板额外节点失败", "error", err)
		}
	}
	return s
}

// Handler 返回路由。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// O1：免鉴权探活（不经过 /api/v1/ 鉴权前缀，仅返回状态与版本）。
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /api/v1/panel", s.handlePanel)
	mux.HandleFunc("GET /api/v1/meta", s.handleMeta)
	mux.HandleFunc("GET /api/v1/overview", s.handleOverview)
	mux.HandleFunc("GET /api/v1/connections", s.handleConnections)
	mux.HandleFunc("GET /api/v1/proxies", s.handleProxies)
	mux.HandleFunc("GET /api/v1/rules", s.handleRules)
	mux.HandleFunc("GET /api/v1/config", s.handleConfig)
	mux.HandleFunc("GET /api/v1/logs", s.handleLogs)
	mux.HandleFunc("GET /api/v1/dns/query", s.handleDNSQuery)
	mux.HandleFunc("GET /api/v1/xray/tags", s.handleXrayTags)
	mux.HandleFunc("GET /api/v1/events", s.handleEvents)

	// O4：写操作审计（只读列表；记录由各写接口产生）。
	mux.HandleFunc("GET /api/v1/audit/actions", s.handleAuditActions)

	// O1：同步器状态与手动触发（只读 state.json；触发命令来自 panel.yaml 固定 argv）。
	mux.HandleFunc("GET /api/v1/sync", s.handleSyncStatus)
	mux.HandleFunc("POST /api/v1/sync/run", s.handleSyncRun)

	// P2 交互写操作（D15 约束：只操作运行态，不写 live 配置文件）。
	mux.HandleFunc("DELETE /api/v1/connections", s.handleCloseAllConnections)
	mux.HandleFunc("DELETE /api/v1/connections/{id}", s.handleCloseConnection)
	mux.HandleFunc("PUT /api/v1/proxies/{name}", s.handleSelectProxy)
	mux.HandleFunc("GET /api/v1/proxies/{name}/delay", s.handleProxyDelay)
	mux.HandleFunc("GET /api/v1/providers", s.handleProviders)
	mux.HandleFunc("GET /api/v1/providers/{name}", s.handleProviderDetail)
	mux.HandleFunc("PUT /api/v1/providers/{name}", s.handleProviderUpdate)
	mux.HandleFunc("GET /api/v1/providers/{name}/healthcheck", s.handleProviderHealthcheck)
	mux.HandleFunc("PATCH /api/v1/rules/disable", s.handleRulesDisable)
	mux.HandleFunc("PATCH /api/v1/configs", s.handleConfigsPatch)
	// 运行配置、分组测速、规则 provider 与缓存运维（P8.6：更多可修改能力）。
	mux.HandleFunc("GET /api/v1/configs/runtime", s.handleRuntimeConfig)
	mux.HandleFunc("PATCH /api/v1/configs/runtime", s.handleRuntimeConfigPatch)
	mux.HandleFunc("GET /api/v1/groups/{name}/delay", s.handleGroupDelay)
	mux.HandleFunc("GET /api/v1/rule-providers", s.handleRuleProviders)
	mux.HandleFunc("PUT /api/v1/rule-providers/{name}", s.handleRuleProviderUpdate)
	mux.HandleFunc("POST /api/v1/cache/fakeip/flush", s.handleFlushFakeIP)
	mux.HandleFunc("POST /api/v1/cache/dns/flush", s.handleFlushDNSCache)

	// P3 配置编辑与安全下发（design D15/§16.5）。
	mux.HandleFunc("GET /api/v1/config/edit", s.handleConfigEdit)
	mux.HandleFunc("POST /api/v1/config/validate", s.handleConfigValidate)
	mux.HandleFunc("POST /api/v1/config/diff", s.handleConfigDiff)
	mux.HandleFunc("POST /api/v1/config/apply", s.handleConfigApply)
	mux.HandleFunc("GET /api/v1/config/apply/progress", s.handleConfigApplyProgress)
	mux.HandleFunc("GET /api/v1/config/history", s.handleConfigHistory)

	// P9 订阅档案与节点导入/导出；/sub/{token} 是内置订阅输出（不受鉴权中间件保护）。
	mux.HandleFunc("GET /api/v1/backup/export", s.handleBackupExport)
	mux.HandleFunc("POST /api/v1/backup/import", s.handleBackupImport)
	mux.HandleFunc("GET /api/v1/profiles", s.handleProfilesList)
	mux.HandleFunc("POST /api/v1/profiles", s.handleProfileCreate)
	mux.HandleFunc("GET /api/v1/profiles/export", s.handleProfilesExportAll)
	mux.HandleFunc("GET /api/v1/profiles/{id}", s.handleProfileGet)
	mux.HandleFunc("PATCH /api/v1/profiles/{id}", s.handleProfileUpdate)
	mux.HandleFunc("DELETE /api/v1/profiles/{id}", s.handleProfileDelete)
	mux.HandleFunc("POST /api/v1/profiles/{id}/refresh", s.handleProfileRefresh)
	mux.HandleFunc("POST /api/v1/profiles/{id}/nodes", s.handleProfileAddNodes)
	mux.HandleFunc("DELETE /api/v1/profiles/{id}/nodes/{name}", s.handleProfileRemoveNode)
	mux.HandleFunc("GET /api/v1/profiles/{id}/nodes/export", s.handleProfileExport)
	mux.HandleFunc("POST /api/v1/profiles/{id}/duplicate", s.handleProfileDuplicate)
	mux.HandleFunc("GET /api/v1/profiles/{id}/subscription", s.handleProfileSubscription)
	mux.HandleFunc("GET /sub/{token}", s.handlePublicSubscription)
	// 旧 /ui 入口（历史 MetaCubeXD）：原生 HTTPS 后由 server 直接 302 到 /，不再依赖 nginx redirect。
	// 仅精确匹配 /ui 与 /ui/；其它 /ui/... 仍走 SPA 回退，不影响前端与 API。
	mux.HandleFunc("GET /ui", s.handleUIRedirect)
	mux.HandleFunc("GET /ui/{$}", s.handleUIRedirect)
	mux.Handle("/", s.web)
	return mux
}

// handleUIRedirect 把旧的 /ui 入口 302 到面板根路径。
func (s *Server) handleUIRedirect(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/", http.StatusFound)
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

// waitRetry 在重连前等待指定间隔；ctx 取消时返回 false。
func (s *Server) waitRetry(delay time.Duration) bool {
	select {
	case <-s.ctx.Done():
		return false
	case <-time.After(delay):
		return true
	}
}

// pumpStream 维持一条上游流：建立失败或中途断开时按固定间隔重连，
// 直到 ctx 取消；内核明确不支持（core.ErrUnsupported）时直接退出。
// 这样 mihomo 重启不会让面板的实时数据永久停止更新（生产运维要求）。
func pumpStream[T any](s *Server, name string, retry time.Duration, quiet bool, open func(context.Context) (<-chan T, error), publish func(T)) {
	for {
		if s.ctx.Err() != nil {
			return
		}
		ch, err := open(s.ctx)
		if err != nil {
			if errors.Is(err, core.ErrUnsupported) {
				s.logger.Debug("内核不支持"+name+"流", "error", err)
				return
			}
			if quiet {
				s.logger.Debug(name+"流建立失败，重试中", "error", err)
			} else {
				s.logger.Warn(name+"流建立失败，重试中", "error", err)
			}
			if !s.waitRetry(retry) {
				return
			}
			continue
		}
		closed := false
		for !closed {
			select {
			case <-s.ctx.Done():
				return
			case v, ok := <-ch:
				if !ok {
					closed = true
					break
				}
				publish(v)
			}
		}
		if s.ctx.Err() != nil {
			return
		}
		if quiet {
			s.logger.Debug(name + "流已断开，重连中")
		} else {
			s.logger.Warn(name + "流已断开，重连中")
		}
		if !s.waitRetry(retry) {
			return
		}
	}
}

func (s *Server) pumpTraffic() {
	pumpStream(s, "流量", 2*time.Second, false, s.core.TrafficStream, func(v core.Traffic) {
		s.traffic.Publish(v)
	})
}

func (s *Server) pumpMemory() {
	pumpStream(s, "内存", 2*time.Second, false, s.core.MemoryStream, func(v core.Memory) {
		s.memory.Publish(v)
	})
}

func (s *Server) pumpConnections() {
	open := func(ctx context.Context) (<-chan []core.Connection, error) {
		return s.core.ConnectionsStream(ctx, time.Second)
	}
	pumpStream(s, "连接", 2*time.Second, true, open, func(v []core.Connection) {
		// 连接快照较大（5k 连接约 1.8MB）：在发布端只序列化一次，
		// 所有 SSE 订阅者共享同一份字节，避免每客户端重复分配（P7 预算）。
		payload, err := json.Marshal(struct {
			Connections []core.Connection `json:"connections"`
		}{Connections: v})
		if err != nil {
			s.logger.Debug("连接快照序列化失败", "error", err)
			return
		}
		s.conns.Publish(payload)
	})
}

func (s *Server) pumpLogs() {
	open := func(ctx context.Context) (<-chan core.LogEntry, error) {
		return s.core.LogsStream(ctx, "info")
	}
	pumpStream(s, "日志", 30*time.Second, true, open, func(v core.LogEntry) {
		s.logs.Publish(v)
		s.appendLog(v)
	})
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
	conns = filterConnections(conns, r.URL.Query().Get("search"), queryInt(r, "limit", 0, 100000))
	writeJSON(w, http.StatusOK, map[string]any{"connections": conns})
}

// handleXrayTags 返回 Xray 按 inbound/outbound/user 标签聚合的流量（P4.2）。
func (s *Server) handleXrayTags(w http.ResponseWriter, r *http.Request) {
	reader, ok := s.core.(core.TagReader)
	if !ok {
		s.writeError(w, core.ErrUnsupported)
		return
	}
	tags, err := reader.TagStats(r.Context())
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags})
}

// handleLogs 返回最近日志（环形缓冲）：?level=&limit=。
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	level := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("level")))
	limit := queryInt(r, "limit", 100, LogRingSize)

	s.logMu.RLock()
	entries := make([]core.LogEntry, len(s.logRing))
	copy(entries, s.logRing)
	s.logMu.RUnlock()

	out := make([]core.LogEntry, 0, len(entries))
	for _, e := range entries {
		if level != "" && !logLevelMatch(e.Level, level) {
			continue
		}
		out = append(out, e)
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": out})
}

func (s *Server) appendLog(e core.LogEntry) {
	s.logMu.Lock()
	if len(s.logRing) == LogRingSize {
		copy(s.logRing, s.logRing[1:])
		s.logRing[len(s.logRing)-1] = e
	} else {
		s.logRing = append(s.logRing, e)
	}
	s.logMu.Unlock()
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
			if !sseRaw(w, flusher, "connections", v) {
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

// sseRaw 发送已序列化的 JSON 负载（共享字节避免重复 marshal；
// 分块写入避免 fmt 对 1.8MB 级快照做整块拷贝）。
func sseRaw(w http.ResponseWriter, f http.Flusher, event string, payload []byte) bool {
	if _, err := io.WriteString(w, "event: "+event+"\ndata: "); err != nil {
		return false
	}
	if _, err := w.Write(payload); err != nil {
		return false
	}
	if _, err := io.WriteString(w, "\n\n"); err != nil {
		return false
	}
	f.Flush()
	return true
}

// handlePanel 返回面板自身构建与运行信息（设置页「关于」）。
func (s *Server) handlePanel(w http.ResponseWriter, r *http.Request) {
	info := s.panel
	if info.StartedAt.IsZero() {
		info.StartedAt = s.startedAt
	}
	writeJSON(w, http.StatusOK, info)
}

// errBadRequest 是请求参数类错误哨兵（映射 400）。
var errBadRequest = errors.New("请求参数错误")

func (s *Server) writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, errBadRequest):
		status = http.StatusBadRequest
	case errors.Is(err, core.ErrUnsupported):
		status = http.StatusNotImplemented
	case errors.Is(err, profiles.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, profiles.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, profiles.ErrInvalid):
		status = http.StatusBadRequest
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

// queryInt 解析正整数查询参数，非法/缺省返回 def，并限制在 [1,max] 内（def 为 0 表示不限）。
func queryInt(r *http.Request, key string, def, max int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return def
	}
	if max > 0 && n > max {
		return max
	}
	return n
}

// filterConnections 按 search 子串过滤（host/process/rule/链/来源/目标），limit<=0 表示不限。
func filterConnections(conns []core.Connection, search string, limit int) []core.Connection {
	needle := strings.ToLower(strings.TrimSpace(search))
	if needle != "" {
		filtered := make([]core.Connection, 0, len(conns))
		for _, c := range conns {
			fields := []string{
				c.Host, c.Process, c.Rule, c.RulePayload,
				c.SourceIP, c.DestinationIP, strings.Join(c.Chains, " "),
			}
			haystack := strings.ToLower(strings.Join(fields, " "))
			if strings.Contains(haystack, needle) {
				filtered = append(filtered, c)
			}
		}
		conns = filtered
	}
	if limit > 0 && len(conns) > limit {
		conns = conns[:limit]
	}
	return conns
}

// logLevelMatch 判断 level 是否达到请求的最低级别（debug<info<warning<error）。
func logLevelMatch(level, want string) bool {
	rank := map[string]int{"debug": 0, "info": 1, "warning": 2, "warn": 2, "error": 3}
	got, ok := rank[strings.ToLower(level)]
	if !ok {
		return false
	}
	min, ok := rank[want]
	if !ok {
		return true
	}
	return got >= min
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
