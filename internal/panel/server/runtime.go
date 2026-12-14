package server

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

// runtimeOrder 是运行配置页展示/编辑的字段顺序（与 mihomo /configs 一致）。
var runtimeOrder = []string{
	"mode", "log-level", "mixed-port", "allow-lan", "ipv6", "bind-address",
	"interface-name", "tcp-concurrent", "unified-delay", "find-process-mode", "routing-mark", "tun",
}

// runtimeField 校验单个运行配置字段，返回规范化后的值。
type runtimeField func(raw any) (any, error)

// runtimeFields 是允许通过面板修改的运行配置白名单（D15：只改运行态，不写 live）。
var runtimeFields = map[string]runtimeField{
	"mode":              enumField("rule", "global", "direct"),
	"log-level":         enumField("silent", "error", "warning", "info", "debug"),
	"allow-lan":         boolField,
	"ipv6":              boolField,
	"tcp-concurrent":    boolField,
	"unified-delay":     boolField,
	"mixed-port":        portField,
	"routing-mark":      nonNegativeIntField,
	"bind-address":      stringField,
	"interface-name":    stringField,
	"find-process-mode": enumField("off", "strict", "always"),
	"tun":               tunField,
}

func enumField(allowed ...string) runtimeField {
	set := make(map[string]bool, len(allowed))
	for _, v := range allowed {
		set[v] = true
	}
	joined := strings.Join(allowed, "/")
	return func(raw any) (any, error) {
		s, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("必须是字符串（%s）", joined)
		}
		if !set[s] {
			return nil, fmt.Errorf("取值必须是 %s，收到 %q", joined, s)
		}
		return s, nil
	}
}

func boolField(raw any) (any, error) {
	v, ok := raw.(bool)
	if !ok {
		return nil, fmt.Errorf("必须是布尔值")
	}
	return v, nil
}

func stringField(raw any) (any, error) {
	v, ok := raw.(string)
	if !ok {
		return nil, fmt.Errorf("必须是字符串")
	}
	return v, nil
}

func numberValue(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func portField(raw any) (any, error) {
	f, ok := numberValue(raw)
	if !ok || math.Trunc(f) != f {
		return nil, fmt.Errorf("必须是整数端口")
	}
	if f < 1 || f > 65535 {
		return nil, fmt.Errorf("端口必须在 1–65535 之间")
	}
	return int(f), nil
}

func nonNegativeIntField(raw any) (any, error) {
	f, ok := numberValue(raw)
	if !ok || math.Trunc(f) != f {
		return nil, fmt.Errorf("必须是非负整数")
	}
	if f < 0 || f > 1<<20 {
		return nil, fmt.Errorf("取值范围 0–%d", 1<<20)
	}
	return int(f), nil
}

// tunField 只允许修改 tun.enable（其他 tun 字段涉及网络接管，留给配置文件/安全下发）。
func tunField(raw any) (any, error) {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("必须是对象，例如 {\"enable\": true}")
	}
	for k := range m {
		if k != "enable" {
			return nil, fmt.Errorf("运行时只允许修改 tun.enable，收到 %q", k)
		}
	}
	enable, ok := m["enable"].(bool)
	if !ok {
		return nil, fmt.Errorf("tun.enable 必须是布尔值")
	}
	return map[string]any{"enable": enable}, nil
}

// validateRuntimePatch 校验并规范化补丁；错误信息面向用户。
func validateRuntimePatch(patch map[string]any) (map[string]any, error) {
	if len(patch) == 0 {
		return nil, fmt.Errorf("运行配置为空")
	}
	out := make(map[string]any, len(patch))
	keys := make([]string, 0, len(patch))
	for k := range patch {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		field, ok := runtimeFields[key]
		if !ok {
			return nil, fmt.Errorf("不支持修改运行配置项 %q", key)
		}
		value, err := field(patch[key])
		if err != nil {
			return nil, fmt.Errorf("运行配置项 %q: %w", key, err)
		}
		out[key] = value
	}
	return out, nil
}

// runtimeSnapshot 从内核原始配置中提取可编辑字段。
func runtimeSnapshot(raw map[string]any) map[string]any {
	out := make(map[string]any, len(runtimeOrder))
	for _, key := range runtimeOrder {
		if value, ok := raw[key]; ok {
			out[key] = value
		}
	}
	if tun, ok := out["tun"].(map[string]any); ok {
		out["tun"] = map[string]any{"enable": tun["enable"]}
	}
	return out
}

// handleRuntimeConfig 返回可编辑的运行配置：GET /api/v1/configs/runtime。
func (s *Server) handleRuntimeConfig(w http.ResponseWriter, r *http.Request) {
	raw, err := s.core.RawConfig(r.Context())
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": runtimeSnapshot(raw)})
}

// handleRuntimeConfigPatch 修改运行配置（不落盘）：PATCH /api/v1/configs/runtime。
func (s *Server) handleRuntimeConfigPatch(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读取请求体失败: " + err.Error()})
		return
	}
	var patch map[string]any
	if err := json.Unmarshal(body, &patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体不是合法 JSON: " + err.Error()})
		return
	}
	cleaned, err := validateRuntimePatch(patch)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	detail := runtimePatchDetail(cleaned)
	if err := ctrl.PatchConfig(r.Context(), cleaned); err != nil {
		s.recordAudit(r, "runtime.patch", "runtime", err, detail)
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "runtime.patch", "runtime", nil, detail)
	w.WriteHeader(http.StatusNoContent)
}

// handleGroupDelay 测试分组内全部节点延迟：GET /api/v1/groups/{name}/delay。
func (s *Server) handleGroupDelay(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	group := strings.TrimSpace(r.PathValue("name"))
	if group == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "分组名称不能为空"})
		return
	}
	probeURL := strings.TrimSpace(r.URL.Query().Get("url"))
	timeout := 5 * time.Second
	if raw := strings.TrimSpace(r.URL.Query().Get("timeout")); raw != "" {
		ms, err := strconv.Atoi(raw)
		if err != nil || ms <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "timeout 必须是正整数（毫秒）"})
			return
		}
		timeout = time.Duration(ms) * time.Millisecond
	}
	delays, err := ctrl.TestGroupDelay(r.Context(), group, probeURL, timeout)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"delays": delays})
}

// handleRuleProviders 列出规则 provider：GET /api/v1/rule-providers。
func (s *Server) handleRuleProviders(w http.ResponseWriter, r *http.Request) {
	reader, ok := s.core.(core.RuleProviderReader)
	if !ok {
		s.writeError(w, fmt.Errorf("%w: 当前内核不支持规则 provider", core.ErrUnsupported))
		return
	}
	providers, err := reader.RuleProviders(r.Context())
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers})
}

// handleRuleProviderUpdate 触发规则 provider 更新：PUT /api/v1/rule-providers/{name}。
func (s *Server) handleRuleProviderUpdate(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "规则 provider 名称不能为空"})
		return
	}
	if err := ctrl.UpdateRuleProvider(r.Context(), name); err != nil {
		s.recordAudit(r, "rule_provider.update", name, err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "rule_provider.update", name, nil, "")
	w.WriteHeader(http.StatusNoContent)
}

// handleFlushFakeIP 清空 fake-ip 缓存：POST /api/v1/cache/fakeip/flush。
func (s *Server) handleFlushFakeIP(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	if err := ctrl.FlushFakeIP(r.Context()); err != nil {
		s.recordAudit(r, "cache.flush", "fakeip", err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "cache.flush", "fakeip", nil, "")
	w.WriteHeader(http.StatusNoContent)
}

// handleFlushDNSCache 清空 DNS 缓存：POST /api/v1/cache/dns/flush。
func (s *Server) handleFlushDNSCache(w http.ResponseWriter, r *http.Request) {
	ctrl := s.controller(w)
	if ctrl == nil {
		return
	}
	if err := ctrl.FlushDNSCache(r.Context()); err != nil {
		s.recordAudit(r, "cache.flush", "dns", err, "")
		s.writeError(w, err)
		return
	}
	s.recordAudit(r, "cache.flush", "dns", nil, "")
	w.WriteHeader(http.StatusNoContent)
}
