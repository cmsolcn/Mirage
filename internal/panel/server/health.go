package server

import (
	"net/http"
	"time"
)

// handleHealthz 是免鉴权探活接口（O1/design §16.15）。
// 只返回状态、版本与时间，不含节点、路径或任何凭据；供原生 HTTPS/监控做存活探测。
func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"version": s.panel.Version,
		"commit":  s.panel.Commit,
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}
