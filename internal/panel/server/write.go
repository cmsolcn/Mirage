package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

// P2 写操作默认参数（与 mihomo API 一致）。
const (
	defaultProbeURL = "http://www.gstatic.com/generate_204"
	defaultDelayMS  = 5000
	maxBodySize     = 12 << 20
)

// controller 返回内核的控制能力；不支持时写 501 响应。
func (s *Server) controller(w http.ResponseWriter) core.Controller {
	c, ok := s.core.(core.Controller)
	if !ok {
		s.writeError(w, fmt.Errorf("%w: 当前内核不支持交互操作", core.ErrUnsupported))
		return nil
	}
	return c
}

// decodeBody 解析请求 JSON，失败时写 400 并返回 false。
func (s *Server) decodeBody(w http.ResponseWriter, r *http.Request, out any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBodySize))
	if err := dec.Decode(out); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体不是合法 JSON: " + err.Error()})
		return false
	}
	return true
}

// handleCloseConnection 关闭单条连接：DELETE /api/v1/connections/{id}。
func (s *Server) handleCloseConnection(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "连接 id 不能为空"})
		return
	}
	if err := ctrl.CloseConnection(r.Context(), id); err != nil {
		s.recordAudit(r, "connection.close", id, err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "connection.close", id, nil, "")
	w.WriteHeader(http.StatusNoContent)
}

// handleCloseAllConnections 关闭全部连接：DELETE /api/v1/connections。
func (s *Server) handleCloseAllConnections(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	if err := ctrl.CloseAllConnections(r.Context()); err != nil {
		s.recordAudit(r, "connection.close_all", "all", err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "connection.close_all", "all", nil, "")
	w.WriteHeader(http.StatusNoContent)
}

// handleSelectProxy 切换分组选择：PUT /api/v1/proxies/{name} body {"name":"节点"}。
func (s *Server) handleSelectProxy(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	group := strings.TrimSpace(r.PathValue("name"))
	var body struct {
		Name string `json:"name"`
	}
	if !s.decodeBody(w, r, &body) {
		return
	}
	node := strings.TrimSpace(body.Name)
	if err := ctrl.SelectProxy(r.Context(), group, node); err != nil {
		s.recordAudit(r, "proxy.select", group, err, node)
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "proxy.select", group, nil, node)
	w.WriteHeader(http.StatusNoContent)
}

// handleProxyDelay 测速：GET /api/v1/proxies/{name}/delay?url=&timeout=ms。
// 探测失败（如超时）返回 200 + {"delay":0,"error":...}，便于前端逐节点展示失败。
func (s *Server) handleProxyDelay(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	probeURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if probeURL == "" {
		probeURL = defaultProbeURL
	}
	timeoutMS := defaultDelayMS
	if raw := r.URL.Query().Get("timeout"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			timeoutMS = n
		}
	}
	delay, err := ctrl.TestDelay(r.Context(), name, probeURL, time.Duration(timeoutMS)*time.Millisecond)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"delay": 0, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"delay": delay})
}

// handleProviders 列出 provider：GET /api/v1/providers。
func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	reader, ok := s.core.(core.ProviderReader)
	if !ok {
		s.writeError(w, fmt.Errorf("%w: 当前内核不支持 provider", core.ErrUnsupported))
		return
	}
	providers, err := reader.Providers(r.Context())
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers})
}

// handleProviderDetail 读取代理 provider 详情：GET /api/v1/providers/{name}。
func (s *Server) handleProviderDetail(w http.ResponseWriter, r *http.Request) {
	reader, ok := s.core.(core.ProviderDetailReader)
	if !ok {
		s.writeError(w, fmt.Errorf("%w: 当前内核不支持 provider 详情", core.ErrUnsupported))
		return
	}
	detail, err := reader.ProviderDetail(r.Context(), strings.TrimSpace(r.PathValue("name")))
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// handleProviderUpdate 更新 provider：PUT /api/v1/providers/{name}。
func (s *Server) handleProviderUpdate(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if err := ctrl.UpdateProvider(r.Context(), name); err != nil {
		s.recordAudit(r, "provider.update", name, err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "provider.update", name, nil, "")
	w.WriteHeader(http.StatusNoContent)
}

// handleProviderHealthcheck 健康检查：GET /api/v1/providers/{name}/healthcheck。
func (s *Server) handleProviderHealthcheck(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if err := ctrl.HealthCheckProvider(r.Context(), name); err != nil {
		s.recordAudit(r, "provider.healthcheck", name, err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "provider.healthcheck", name, nil, "")
	w.WriteHeader(http.StatusNoContent)
}

// handleRulesDisable 规则临时禁用：PATCH /api/v1/rules/disable body {"0":false,"1":true}。
func (s *Server) handleRulesDisable(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	raw := map[string]bool{}
	if !s.decodeBody(w, r, &raw) {
		return
	}
	disabled := make(map[int]bool, len(raw))
	for k, off := range raw {
		idx, err := strconv.Atoi(strings.TrimSpace(k))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("规则下标 %q 不是数字", k)})
			return
		}
		if idx < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "规则下标不能为负"})
			return
		}
		disabled[idx] = off
	}
	detail := ruleDisabledDetail(disabled)
	if err := ctrl.SetRulesDisabled(r.Context(), disabled); err != nil {
		s.recordAudit(r, "rules.disable", "", err, detail)
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "rules.disable", "", nil, detail)
	w.WriteHeader(http.StatusNoContent)
}

// handleConfigsPatch 运行配置热更新：PATCH /api/v1/configs（P2 仅支持 log-level）。
func (s *Server) handleConfigsPatch(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	patch := map[string]any{}
	if !s.decodeBody(w, r, &patch) {
		return
	}
	unsupported := make([]string, 0)
	for key := range patch {
		if key != "log-level" {
			unsupported = append(unsupported, key)
		}
	}
	if len(unsupported) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "P2 仅支持热更新 log-level，暂不支持: " + strings.Join(unsupported, ", "),
		})
		return
	}
	level, ok := patch["log-level"].(string)
	if !ok || strings.TrimSpace(level) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "log-level 必须是字符串"})
		return
	}
	if err := ctrl.SetLogLevel(r.Context(), level); err != nil {
		s.recordAudit(r, "configs.patch", "log-level", err, level)
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "configs.patch", "log-level", nil, level)
	w.WriteHeader(http.StatusNoContent)
}
