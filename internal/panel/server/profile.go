package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
	"github.com/cmsolcn/mirage/internal/panel/profiles"
)

// profileFetchTimeout 是面板拉取远程订阅的超时。
const profileFetchTimeout = 20 * time.Second

var profileFetchClient = &http.Client{Timeout: profileFetchTimeout}

type profilePayload struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	URL           string `json:"url"`
	UserAgent     string `json:"user_agent"`
	IntervalHours int    `json:"interval_hours"`
	Content       string `json:"content"`
}

type profileUpdatePayload struct {
	Name          *string `json:"name"`
	URL           *string `json:"url"`
	UserAgent     *string `json:"user_agent"`
	IntervalHours *int    `json:"interval_hours"`
}

type profileNodesPayload struct {
	YAML    string `json:"yaml"`
	Replace bool   `json:"replace"`
}

// profileStore 返回订阅仓库；未启用时写 501 并返回 nil。
func (s *Server) profileStore(w http.ResponseWriter) profiles.Store {
	if s.profiles == nil {
		s.writeError(w, fmt.Errorf("%w: 订阅管理未启用（未配置 profiles.dir）", core.ErrUnsupported))
		return nil
	}
	return s.profiles
}

// fetchProfileContent 拉取远程订阅（正文+响应头元数据）；网络类错误映射为 502。
func (s *Server) fetchProfileContent(w http.ResponseWriter, r *http.Request, rawURL, userAgent string) (*profiles.FetchResult, bool) {
	result, err := profiles.FetchSubscription(r.Context(), profiles.FetchOptions{
		Doer:      profileFetchClient,
		URL:       rawURL,
		UserAgent: userAgent,
		Timeout:   profileFetchTimeout,
	})
	if err == nil {
		return result, true
	}
	if errors.Is(err, profiles.ErrInvalid) {
		s.writeError(w, err)
		return nil, false
	}
	s.logger.Warn("拉取订阅失败", "error", err)
	writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
	return nil, false
}

// handleProfilesList 返回订阅档案列表。
func (s *Server) handleProfilesList(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	list, err := store.List()
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profiles": list})
}

// handleProfileCreate 新建订阅档案（remote 先拉取，manual 直接校验内容）。
func (s *Server) handleProfileCreate(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	var payload profilePayload
	if !s.decodeBody(w, r, &payload) {
		return
	}
	kind := strings.TrimSpace(payload.Type)
	if kind == "" {
		kind = profiles.TypeManual
	}
	var content []byte
	var userinfo string
	if kind == profiles.TypeRemote {
		fetched, ok := s.fetchProfileContent(w, r, payload.URL, payload.UserAgent)
		if !ok {
			return
		}
		content = fetched.Body
		userinfo = fetched.Meta.Userinfo
		// P11：Profile-Update-Interval 同步为 interval_hours；响应头缺失时保留请求值。
		if fetched.Meta.IntervalHours > 0 {
			payload.IntervalHours = fetched.Meta.IntervalHours
		}
	} else {
		content = []byte(payload.Content)
	}
	detail, err := store.Create(profiles.Input{
		Name:          payload.Name,
		Type:          kind,
		URL:           payload.URL,
		UserAgent:     payload.UserAgent,
		IntervalHours: payload.IntervalHours,
		Content:       content,
		Userinfo:      userinfo,
	})
	if err != nil {
		s.recordAudit(r, "profile.create", payload.Name, err, kind)
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "profile.create", detail.ID, nil, kind)
	s.syncExtraNodes()
	writeJSON(w, http.StatusCreated, detail)
}

// handleProfileGet 返回订阅档案详情（含节点摘要与内置订阅地址）。
func (s *Server) handleProfileGet(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	detail, err := store.Get(r.PathValue("id"))
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// handleProfileUpdate 更新元数据。
func (s *Server) handleProfileUpdate(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	var payload profileUpdatePayload
	if !s.decodeBody(w, r, &payload) {
		return
	}
	detail, err := store.Update(r.PathValue("id"), profiles.Update{
		Name:          payload.Name,
		URL:           payload.URL,
		UserAgent:     payload.UserAgent,
		IntervalHours: payload.IntervalHours,
	})
	if err != nil {
		s.recordAudit(r, "profile.update", r.PathValue("id"), err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "profile.update", r.PathValue("id"), nil, "")
	writeJSON(w, http.StatusOK, detail)
}

// handleProfileDelete 删除订阅档案。
func (s *Server) handleProfileDelete(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	if err := store.Delete(r.PathValue("id")); err != nil {
		s.recordAudit(r, "profile.delete", r.PathValue("id"), err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "profile.delete", r.PathValue("id"), nil, "")
	s.syncExtraNodes()
	w.WriteHeader(http.StatusNoContent)
}

// handleProfileRefresh 重新拉取远程订阅并替换快照。
func (s *Server) handleProfileRefresh(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	detail, err := store.Get(r.PathValue("id"))
	if err != nil {
		s.recordAudit(r, "profile.refresh", r.PathValue("id"), err, "")
		s.writeError(w, err)
		return
	}
	if detail.Type != profiles.TypeRemote || strings.TrimSpace(detail.URL) == "" {
		s.recordAudit(r, "profile.refresh", detail.ID, fmt.Errorf("仅 remote 类型支持刷新"), "")
		s.writeError(w, fmt.Errorf("%w: 仅 remote 类型支持刷新", profiles.ErrInvalid))
		return
	}
	fetched, ok := s.fetchProfileContent(w, r, detail.URL, detail.UserAgent)
	if !ok {
		s.recordAudit(r, "profile.refresh", detail.ID, fmt.Errorf("拉取订阅失败"), "")
		return
	}
	detail, err = store.ReplaceContent(detail.ID, fetched.Body, fetched.Meta.Userinfo, fetched.Meta.IntervalHours)
	if err != nil {
		s.recordAudit(r, "profile.refresh", detail.ID, err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "profile.refresh", detail.ID, nil, fmt.Sprintf("nodes=%d", detail.NodeCount))
	s.syncExtraNodes()
	writeJSON(w, http.StatusOK, detail)
}

// handleProfileAddNodes 导入节点（YAML 或 JSON 数组）。
func (s *Server) handleProfileAddNodes(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	var payload profileNodesPayload
	if !s.decodeBody(w, r, &payload) {
		return
	}
	id := r.PathValue("id")
	beforeDetail, beforeErr := store.Get(id)
	result, err := store.AddNodes(id, []byte(payload.YAML), payload.Replace)
	if err != nil {
		s.recordAudit(r, "profile.import_nodes", id, err, "")
		s.writeError(w, err)
		return
	}
	if beforeErr == nil && beforeDetail.Type == profiles.TypeRemote {
		afterDetail, aerr := store.Get(id)
		if aerr == nil {
			s.updateRemoteImports(id, payload.Replace, nodeNames(beforeDetail.Nodes), nodeNames(afterDetail.Nodes))
		}
	}
	s.syncExtraNodes()
	detail := fmt.Sprintf("added=%d replaced=%d", result.Added, result.Replaced)
	s.recordAudit(r, "profile.import_nodes", id, nil, detail)
	writeJSON(w, http.StatusOK, result)
}

// handleProfileRemoveNode 删除节点。
func (s *Server) handleProfileRemoveNode(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	id := r.PathValue("id")
	name := r.PathValue("name")
	detail, err := store.RemoveNode(id, name)
	if err != nil {
		s.recordAudit(r, "profile.remove_node", id, err, name)
		s.writeError(w, err)
		return
	}
	s.removeRemoteImport(id, name)
	s.syncExtraNodes()
	s.recordAudit(r, "profile.remove_node", id, nil, name)
	writeJSON(w, http.StatusOK, detail)
}

// handleProfileDuplicate 复制订阅档案：POST /api/v1/profiles/{id}/duplicate。
func (s *Server) handleProfileDuplicate(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	sourceID := r.PathValue("id")
	detail, err := store.Duplicate(sourceID)
	if err != nil {
		s.recordAudit(r, "profile.duplicate", sourceID, err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "profile.duplicate", detail.ID, nil, "from="+sourceID)
	writeJSON(w, http.StatusCreated, detail)
}

// handleProfilesExportAll 导出全部档案节点：GET /api/v1/profiles/export?format=yaml|json。
// 仅包含节点（proxies），不包含订阅 URL、内置订阅 token 与用量信息。
func (s *Server) handleProfilesExportAll(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	format := strings.TrimSpace(r.URL.Query().Get("format"))
	data, err := store.ExportAllNodes(format)
	if err != nil {
		s.writeError(w, err)
		return
	}
	if strings.EqualFold(format, "json") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="profiles-nodes.json"`)
	} else {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="profiles-nodes.yaml"`)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// handleProfileExport 导出节点（format=yaml|json）。
func (s *Server) handleProfileExport(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	format := strings.TrimSpace(r.URL.Query().Get("format"))
	data, err := store.ExportNodes(r.PathValue("id"), format)
	if err != nil {
		s.writeError(w, err)
		return
	}
	if strings.EqualFold(format, "json") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="nodes.json"`)
	} else {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="nodes.yaml"`)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// handleProfileSubscription 返回订阅内容预览（YAML）。
func (s *Server) handleProfileSubscription(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	data, err := store.Subscription(r.PathValue("id"))
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeSubscription(w, data, "inline")
}

// handlePublicSubscription 是内置订阅输出端点（不经过鉴权中间件，token 即凭证）。
func (s *Server) handlePublicSubscription(w http.ResponseWriter, r *http.Request) {
	store := s.profileStore(w)
	if store == nil {
		return
	}
	data, err := store.ByToken(r.PathValue("token"))
	if err != nil {
		http.Error(w, "subscription not found", http.StatusNotFound)
		return
	}
	writeSubscription(w, data, "attachment")
}

func writeSubscription(w http.ResponseWriter, data []byte, disposition string) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", disposition+`; filename="mirage-subscription.yaml"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// nodeNames 提取档案节点名列表（用于远程档案导入节点的 manifest 增量记录）。
func nodeNames(nodes []profiles.Node) []string {
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.Name)
	}
	return out
}
