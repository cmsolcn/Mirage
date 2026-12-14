package server

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/cmsolcn/mirage/internal/panel/audit"
	"github.com/cmsolcn/mirage/internal/panel/core"
	"github.com/cmsolcn/mirage/internal/panel/syncview"
)

// handleSyncStatus 返回同步器最近状态（只读 state.json；O1/design §16.15）。
func (s *Server) handleSyncStatus(w http.ResponseWriter, _ *http.Request) {
	if s.sync == nil {
		writeJSON(w, http.StatusOK, syncview.Report{Available: false, Error: "未启用同步器联动"})
		return
	}
	writeJSON(w, http.StatusOK, s.sync.Status())
}

// handleSyncRun 手动触发一次同步（O1/design §16.15）。
//
// 安全约束：命令来自 panel.yaml 的固定 argv（不经 shell、不接受请求参数）；已由鉴权中间件保护
// （需登录 + CSRF + Origin）。退出码语义原样返回（200 + result.exit_code），超时 504、并发冲突 409、
// 未配置 501。
func (s *Server) handleSyncRun(w http.ResponseWriter, r *http.Request) {
	if s.sync == nil {
		s.writeError(w, fmt.Errorf("%w: 未启用同步器联动", core.ErrUnsupported))
		return
	}
	res, err := s.sync.Run(r.Context())
	if err != nil {
		s.recordAudit(r, "sync.run", "manual", err, "")
		switch {
		case errors.Is(err, syncview.ErrNotConfigured):
			s.writeError(w, fmt.Errorf("%w: 未配置手动同步（panel.yaml sync.run_command）", core.ErrUnsupported))
		case errors.Is(err, syncview.ErrBusy):
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		case errors.Is(err, syncview.ErrTimeout):
			writeJSON(w, http.StatusGatewayTimeout, map[string]string{"error": err.Error()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return
	}
	auditResult := audit.ResultOK
	if res.ExitCode != 0 {
		auditResult = audit.ResultError
	}
	s.audit.Record(audit.Entry{
		Actor: auditActor(r), Action: "sync.run", Target: "manual", Result: auditResult,
		Detail: fmt.Sprintf("exit=%d duration_ms=%d", res.ExitCode, res.DurationMS),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"result": res,
		"status": s.sync.Status(),
	})
}
