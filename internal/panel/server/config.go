package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/configstore"
)

// configStore 返回配置仓库；未启用时写 501。
func (s *Server) configStore(w http.ResponseWriter) configstore.Store {
	if s.config == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": configstore.ErrUnavailable.Error()})
		return nil
	}
	return s.config
}

// configRequest 是 validate/diff/apply 的请求体。
type configRequest struct {
	Content string `json:"content"`
	Actor   string `json:"actor,omitempty"`
}

// writeConfigError 把 configstore 错误映射为 HTTP 状态与稳定 JSON。
func (s *Server) writeConfigError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, configstore.ErrInvalid) {
		status = http.StatusBadRequest
	}
	// 回滚类错误保留结果字段，便于前端提示"已回滚/需人工介入"。
	writeJSON(w, status, map[string]any{
		"error":       err.Error(),
		"invalid":     errors.Is(err, configstore.ErrInvalid),
		"rolled_back": errors.Is(err, configstore.ErrRolledBack),
	})
}

// handleConfigEdit 返回 live 原文：GET /api/v1/config/edit。
func (s *Server) handleConfigEdit(w http.ResponseWriter, r *http.Request) {
	store := s.configStore(w)
	if store == nil {
		return
	}
	snapshot, err := store.Read(r.Context())
	if err != nil {
		s.writeConfigError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

// handleConfigValidate 校验候选配置：POST /api/v1/config/validate。
func (s *Server) handleConfigValidate(w http.ResponseWriter, r *http.Request) {
	store := s.configStore(w)
	if store == nil {
		return
	}
	var req configRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "配置内容不能为空", "invalid": true})
		return
	}
	if err := store.Validate(r.Context(), []byte(req.Content)); err != nil {
		s.writeConfigError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true})
}

// handleConfigDiff 返回候选与 live 的差异：POST /api/v1/config/diff。
func (s *Server) handleConfigDiff(w http.ResponseWriter, r *http.Request) {
	store := s.configStore(w)
	if store == nil {
		return
	}
	var req configRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	diff, err := store.Diff(r.Context(), []byte(req.Content))
	if err != nil {
		s.writeConfigError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"diff": diff})
}

// handleConfigApply 校验并安全下发：POST /api/v1/config/apply。
func (s *Server) handleConfigApply(w http.ResponseWriter, r *http.Request) {
	store := s.configStore(w)
	if store == nil {
		return
	}
	var req configRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "配置内容不能为空", "invalid": true})
		return
	}
	actor := strings.TrimSpace(req.Actor)
	if actor == "" {
		actor = "local"
	}
	s.beginApply()
	if setter, ok := store.(interface{ SetOnStage(func(string)) }); ok {
		setter.SetOnStage(s.setApplyStage)
	}
	result, err := store.Apply(r.Context(), []byte(req.Content), actor)
	s.finishApply(err)
	if err != nil {
		s.recordAudit(r, "config.apply", "live", err, "")
		s.writeConfigError(w, err)
		return
	}
	s.recordAudit(r, "config.apply", "live", nil, fmt.Sprintf("applied=%t rolled_back=%t", result.Applied, result.RolledBack))
	writeJSON(w, http.StatusOK, result)
}

// handleConfigApplyProgress 返回当前/最近一次配置应用的真实阶段：GET /api/v1/config/apply/progress。
func (s *Server) handleConfigApplyProgress(w http.ResponseWriter, r *http.Request) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	stage := s.applyStage
	finished := s.applyFinished
	if stage == "" {
		stage = "idle"
		finished = true
	}
	payload := map[string]any{
		"stage":    stage,
		"finished": finished,
	}
	if !s.applyStarted.IsZero() {
		payload["started_at"] = s.applyStarted.Format(time.RFC3339)
	}
	if s.applyErr != "" {
		payload["error"] = s.applyErr
	}
	writeJSON(w, http.StatusOK, payload)
}

// beginApply 重置进度状态并标记开始。
func (s *Server) beginApply() {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	s.applyStage = "validating"
	s.applyStarted = time.Now()
	s.applyFinished = false
	s.applyErr = ""
}

// setApplyStage 由 configstore 在应用各阶段回调。
func (s *Server) setApplyStage(stage string) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	s.applyStage = stage
}

// finishApply 标记应用结束（记录错误摘要）。
func (s *Server) finishApply(err error) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	s.applyFinished = true
	if err == nil {
		s.applyStage = "done"
		return
	}
	s.applyStage = "failed"
	s.applyErr = err.Error()
}

// handleConfigHistory 返回最近审计：GET /api/v1/config/history?limit=20。
func (s *Server) handleConfigHistory(w http.ResponseWriter, r *http.Request) {
	store := s.configStore(w)
	if store == nil {
		return
	}
	limit := queryInt(r, "limit", 20, 200)
	history, err := store.History(r.Context(), limit)
	if err != nil {
		s.writeConfigError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": history})
}

// handleConfigsPatchLimit 保留 strconv 引用（queryInt 在 write.go 已用）。
var _ = strconv.Itoa
