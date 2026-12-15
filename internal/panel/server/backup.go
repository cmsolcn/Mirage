package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/profiles"
)

// maxBackupBodySize 是备份导入请求体上限（多个 5MiB 档案 + JSON 转义余量）。
const maxBackupBodySize = 64 << 20

// decodeBackupBody 解析备份导入 JSON（独立于普通 API 的 12MiB 限制）。
func (s *Server) decodeBackupBody(w http.ResponseWriter, r *http.Request, out any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBackupBodySize))
	if err := dec.Decode(out); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "备份文件不是合法 JSON: " + err.Error()})
		return false
	}
	return true
}

// handleBackupExport 导出全部订阅档案（JSON 附件）；不包含面板密钥/用户哈希。
func (s *Server) handleBackupExport(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	bundle, err := profiles.ExportBundle(store)
	if err != nil {
		s.writeError(w, err)
		return
	}
	data, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		s.writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="mirage-backup-`+time.Now().Format("20060102-150405")+`.json"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(data, '\n'))
}

// handleBackupImport 导入备份包；mode=merge（默认，同名跳过）或 replace（先清空）。
func (s *Server) handleBackupImport(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	var bundle profiles.Bundle
	if !s.decodeBackupBody(w, r, &bundle) {
		return
	}
	mode := r.URL.Query().Get("mode")
	result, err := profiles.ImportBundle(store, &bundle, mode)
	if err != nil {
		s.recordAudit(r, "backup.import", "profiles", err, "mode="+mode)
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "backup.import", "profiles", nil, fmt.Sprintf("mode=%s imported=%d skipped=%d", mode, result.Imported, result.Skipped))
	if result.Skipped > 0 {
		s.logger.Info("备份导入：跳过同名档案", "skipped", result.Skipped, "names", result.SkippedNames)
	}
	s.logger.Info("备份导入完成", "imported", result.Imported, "skipped", result.Skipped, "mode", mode)
	s.syncExtraNodes()
	writeJSON(w, http.StatusOK, result)
}
