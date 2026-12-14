package server

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/cmsolcn/mirage/internal/panel/audit"
	"github.com/cmsolcn/mirage/internal/panel/auth"
)

// auditActor 返回当前请求的操作者：已鉴权用户；本机直连（未启用鉴权）为 local。
func auditActor(r *http.Request) string {
	if name, ok := auth.UserFrom(r.Context()); ok {
		return name
	}
	return "local"
}

// recordAudit 记录一条写操作审计（成功与失败都记录；不包含请求体、凭据与配置内容）。
// err 非空时结果记为 error，detail 为空时用 err 文本（已由 audit 截断）。
func (s *Server) recordAudit(r *http.Request, action, target string, err error, detail string) {
	result := audit.ResultOK
	if err != nil {
		result = audit.ResultError
		detail = strings.TrimSpace(detail)
		if detail == "" {
			detail = err.Error()
		} else {
			detail += " | " + err.Error()
		}
	}
	s.audit.Record(audit.Entry{Actor: auditActor(r), Action: action, Target: target, Result: result, Detail: detail})
}

// handleAuditActions 返回最近写操作审计：GET /api/v1/audit/actions?limit=50。
func (s *Server) handleAuditActions(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 50, audit.RingSize)
	actions := s.audit.Recent(limit)
	if actions == nil {
		actions = []audit.Entry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"actions": actions})
}

// ruleDisabledDetail 生成规则禁用审计摘要（按索引排序，形如 "0=true,1=false"）。
func ruleDisabledDetail(disabled map[int]bool) string {
	keys := make([]int, 0, len(disabled))
	for idx := range disabled {
		keys = append(keys, idx)
	}
	sort.Ints(keys)
	parts := make([]string, 0, len(keys))
	for _, idx := range keys {
		parts = append(parts, fmt.Sprintf("%d=%t", idx, disabled[idx]))
	}
	return strings.Join(parts, ",")
}

// runtimePatchDetail 生成运行时配置审计摘要（按 key 排序，值以短字符串表示）。
func runtimePatchDetail(patch map[string]any) string {
	keys := make([]string, 0, len(patch))
	for key := range patch {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+shortValue(patch[key]))
	}
	return strings.Join(parts, ",")
}

// shortValue 把运行时配置值转成短文本（嵌套对象只给类型占位，避免过长）。
func shortValue(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	default:
		return fmt.Sprintf("%T", value)
	}
}
