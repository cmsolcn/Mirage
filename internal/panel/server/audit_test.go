package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/panel/auth"
	"github.com/cmsolcn/mirage/internal/panel/mock"
)

// auditActions 读取写操作审计列表。
func auditActions(t *testing.T, baseURL string) []map[string]any {
	t.Helper()
	code, body := getJSON(t, baseURL+"/api/v1/audit/actions?limit=50")
	if code != http.StatusOK {
		t.Fatalf("audit actions: code=%d body=%v", code, body)
	}
	raw, _ := body["actions"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func findAction(actions []map[string]any, action string) map[string]any {
	for _, item := range actions {
		if item["action"] == action {
			return item
		}
	}
	return nil
}

func TestAuditActionsRecordsWriteOps(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// 成功：关闭连接
	if code, _, _ := doJSONReq(t, http.MethodDelete, ts.URL+"/api/v1/connections/mock-1", ""); code != http.StatusNoContent {
		t.Fatalf("close connection: %d", code)
	}
	// 成功：切换分组
	if code, _, raw := doJSONReq(t, http.MethodPut, ts.URL+"/api/v1/proxies/PROXY", `{"name":"自动"}`); code != http.StatusNoContent {
		t.Fatalf("select proxy: %d %s", code, raw)
	}
	// 成功：规则禁用
	if code, _, raw := doJSONReq(t, http.MethodPatch, ts.URL+"/api/v1/rules/disable", `{"1":true}`); code != http.StatusNoContent {
		t.Fatalf("rules disable: %d %s", code, raw)
	}
	// 失败：非法规则下标 → 应有 error 记录（400 由内核/校验拒绝，行为不是 204）
	if code, _, _ := doJSONReq(t, http.MethodPatch, ts.URL+"/api/v1/rules/disable", `{"9":true}`); code == http.StatusNoContent {
		t.Fatalf("rules disable index 9 unexpectedly succeeded")
	}

	actions := auditActions(t, ts.URL)
	closeEntry := findAction(actions, "connection.close")
	if closeEntry == nil {
		t.Fatalf("missing connection.close in %v", actions)
	}
	if closeEntry["target"] != "mock-1" || closeEntry["result"] != "ok" || closeEntry["actor"] != "local" {
		t.Fatalf("connection.close entry unexpected: %v", closeEntry)
	}
	sel := findAction(actions, "proxy.select")
	if sel == nil || sel["target"] != "PROXY" || sel["detail"] != "自动" {
		t.Fatalf("proxy.select entry unexpected: %v", sel)
	}
	var ruleOK map[string]any
	for _, item := range actions {
		if item["action"] == "rules.disable" && item["result"] == "ok" {
			ruleOK = item
			break
		}
	}
	if ruleOK == nil || ruleOK["detail"] != "1=true" {
		t.Fatalf("rules.disable entry unexpected: %v", ruleOK)
	}
	// 最新一条应为失败的下标 9 记录
	var failed map[string]any
	for _, item := range actions {
		if item["action"] == "rules.disable" && item["result"] == "error" {
			failed = item
			break
		}
	}
	if failed == nil {
		t.Fatalf("missing failed rules.disable audit entry: %v", actions)
	}
	if detail, _ := failed["detail"].(string); !strings.Contains(detail, "下标") && !strings.Contains(detail, "规则") {
		t.Fatalf("failed detail not readable: %q", detail)
	}
}

func TestAuditActorFromAuthContext(t *testing.T) {
	s := New(Options{Core: mock.New(), Logger: discardLogger()})
	req := httptest.NewRequest(http.MethodPost, "http://example.test/api/v1/x", nil)
	req = req.WithContext(auth.WithUser(req.Context(), "alice"))
	s.recordAudit(req, "test.action", "t", nil, "d")
	entries := s.audit.Recent(1)
	if len(entries) != 1 || entries[0].Actor != "alice" || entries[0].Action != "test.action" {
		t.Fatalf("actor not taken from context: %+v", entries)
	}
}

func TestProfileDuplicateExportAndAudit(t *testing.T) {
	ts := newProfileTestServer(t)

	// 复制示例订阅
	code, created := postJSON(t, ts.URL+"/api/v1/profiles/p-demo0001/duplicate", map[string]any{})
	if code != http.StatusCreated {
		t.Fatalf("duplicate: code=%d body=%v", code, created)
	}
	newID, _ := created["id"].(string)
	if newID == "" || newID == "p-demo0001" {
		t.Fatalf("duplicate id = %q", newID)
	}
	if name, _ := created["name"].(string); !strings.HasSuffix(name, " (副本)") {
		t.Fatalf("duplicate name = %q", name)
	}
	if newID == "" {
		t.Fatalf("missing id")
	}

	// 全局节点导出（YAML / JSON）
	for _, format := range []string{"yaml", "json"} {
		resp, err := http.Get(ts.URL + "/api/v1/profiles/export?format=" + format)
		if err != nil {
			t.Fatalf("export %s: %v", format, err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("export %s: code=%d body=%s", format, resp.StatusCode, raw)
		}
		if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "profiles-nodes."+format) {
			t.Fatalf("export %s disposition = %q", format, cd)
		}
		text := string(raw)
		if !strings.Contains(text, "mirage-profiles-nodes") {
			t.Fatalf("export %s missing kind: %s", format, text)
		}
		if !strings.Contains(text, "示例订阅") {
			t.Fatalf("export %s missing profile name: %s", format, text)
		}
		// 不应包含内置订阅 token / 用量
		if strings.Contains(text, "00112233445566778899aabb") {
			t.Fatalf("export %s leaked subscription token", format)
		}
	}
	// 非法格式 → 400
	code, body := getJSON(t, ts.URL+"/api/v1/profiles/export?format=xml")
	if code != http.StatusBadRequest {
		t.Fatalf("bad export format: code=%d body=%v", code, body)
	}

	// 审计：duplicate 记录（target=新 id，detail=from=旧 id）
	actions := auditActions(t, ts.URL)
	dup := findAction(actions, "profile.duplicate")
	if dup == nil || dup["target"] != newID || !strings.Contains(dup["detail"].(string), "p-demo0001") {
		t.Fatalf("duplicate audit unexpected: %v", dup)
	}

	// 审计不含配置内容/凭据：创建手动档案，内容含敏感口令
	code, manual := postJSON(t, ts.URL+"/api/v1/profiles", map[string]any{
		"name":    "手动档案",
		"type":    "manual",
		"content": "proxies:\n  - name: secret-node\n    type: trojan\n    server: 127.0.0.1\n    port: 443\n    password: SUPER-SECRET-PASSWORD\n",
	})
	if code != http.StatusCreated {
		t.Fatalf("manual create: code=%d body=%v", code, manual)
	}
	_, rawBody := getJSON(t, ts.URL+"/api/v1/audit/actions?limit=100")
	auditRaw, _ := json.Marshal(rawBody)
	if strings.Contains(string(auditRaw), "SUPER-SECRET-PASSWORD") {
		t.Fatalf("audit leaked profile content secret")
	}
	actions = auditActions(t, ts.URL)
	createEntry := findAction(actions, "profile.create")
	if createEntry == nil || createEntry["detail"] != "manual" {
		t.Fatalf("profile.create audit unexpected: %v", createEntry)
	}
}
