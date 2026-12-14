package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/panel/mock"
	"github.com/cmsolcn/mirage/internal/panel/profiles"
)

func getRaw(t *testing.T, url string) (*http.Response, []byte) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func TestBackupExport(t *testing.T) {
	ts := newProfileTestServer(t)
	resp, data := getRaw(t, ts.URL+"/api/v1/backup/export")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export code=%d body=%s", resp.StatusCode, data)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content-type=%q", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, "mirage-backup-") {
		t.Fatalf("content-disposition=%q", cd)
	}
	var bundle profiles.Bundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		t.Fatalf("解析备份: %v", err)
	}
	if bundle.Schema != profiles.BundleSchema || bundle.Kind != profiles.BundleKind {
		t.Fatalf("bundle header=%+v", bundle)
	}
	if len(bundle.Profiles) != 1 {
		t.Fatalf("profiles=%d", len(bundle.Profiles))
	}
	first := bundle.Profiles[0]
	if first.Name != "示例订阅" || first.SubToken != "00112233445566778899aabb" {
		t.Fatalf("profile meta=%+v", first)
	}
	if !strings.Contains(first.Content, "proxies:") {
		t.Fatalf("content 缺少 proxies: %q", first.Content)
	}
	if !strings.Contains(first.Userinfo, "upload=") || !strings.Contains(first.Userinfo, "total=") {
		t.Fatalf("userinfo=%q", first.Userinfo)
	}
	// 备份不应包含面板密钥/用户哈希。
	if strings.Contains(string(data), "password_hash") || strings.Contains(string(data), "mirage_session") {
		t.Fatalf("备份包含敏感字段")
	}
}

func TestBackupImportMergeAndReplace(t *testing.T) {
	ts := newProfileTestServer(t)

	importedContent := "proxies:\n  - name: \"导入节点\"\n    type: vless\n    server: example.com\n    port: 443\n    uuid: 00000000-0000-0000-0000-000000000000\n"
	bundle := profiles.Bundle{
		Schema: profiles.BundleSchema,
		Kind:   profiles.BundleKind,
		Profiles: []profiles.BundleProfile{
			{Name: "示例订阅", Type: "manual", Content: "proxies:\n  - name: \"同名\"\n    type: vless\n    server: example.com\n    port: 443\n    uuid: 00000000-0000-0000-0000-000000000001\n"},
			{Name: "导入订阅", Type: "manual", SubToken: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Content: importedContent, Userinfo: "upload=1; download=2; total=3; expire=4"},
		},
	}

	// merge：同名跳过，新的导入并保留 token / userinfo。
	code, result := postJSON(t, ts.URL+"/api/v1/backup/import", bundle)
	if code != http.StatusOK {
		t.Fatalf("merge code=%d result=%v", code, result)
	}
	if imported, _ := result["imported"].(float64); imported != 1 {
		t.Fatalf("imported=%v", result)
	}
	if skipped, _ := result["skipped"].(float64); skipped != 1 {
		t.Fatalf("skipped=%v", result)
	}
	_, listBody := getJSON(t, ts.URL+"/api/v1/profiles")
	list, _ := listBody["profiles"].([]any)
	if len(list) != 2 {
		t.Fatalf("profiles len=%d", len(list))
	}
	var importedID string
	for _, item := range list {
		m, _ := item.(map[string]any)
		if m["name"] == "导入订阅" {
			importedID, _ = m["id"].(string)
			if m["sub_path"] != "/sub/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
				t.Fatalf("sub_path=%v", m["sub_path"])
			}
			usage, _ := m["usage"].(map[string]any)
			if usage == nil || usage["upload"] != float64(1) || usage["expire"] != float64(4) {
				t.Fatalf("usage=%v", usage)
			}
		}
	}
	if importedID == "" {
		t.Fatalf("未找到导入订阅")
	}
	// 保留的 token 可直接访问公开订阅。
	resp, sub := getRaw(t, ts.URL+"/sub/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(sub), "导入节点") {
		t.Fatalf("sub code=%d body=%q", resp.StatusCode, sub)
	}

	// replace：清空已有并导入。
	replace := profiles.Bundle{
		Schema: profiles.BundleSchema,
		Kind:   profiles.BundleKind,
		Profiles: []profiles.BundleProfile{
			{Name: "替换订阅", Type: "manual", SubToken: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Content: importedContent},
		},
	}
	code, result = postJSON(t, ts.URL+"/api/v1/backup/import?mode=replace", replace)
	if code != http.StatusOK {
		t.Fatalf("replace code=%d result=%v", code, result)
	}
	if imported, _ := result["imported"].(float64); imported != 1 {
		t.Fatalf("replace imported=%v", result)
	}
	_, listBody = getJSON(t, ts.URL+"/api/v1/profiles")
	list, _ = listBody["profiles"].([]any)
	if len(list) != 1 {
		t.Fatalf("replace profiles len=%d", len(list))
	}
	first, _ := list[0].(map[string]any)
	if first["name"] != "替换订阅" {
		t.Fatalf("replace profile=%v", first)
	}
	// 旧 token 应失效。
	resp, _ = getRaw(t, ts.URL+"/sub/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("旧 token code=%d", resp.StatusCode)
	}

	// 非法导入：零变更。
	invalidCases := []struct {
		name   string
		url    string
		body   any
		expect int
	}{
		{"坏 JSON", ts.URL + "/api/v1/backup/import", "not-an-object", http.StatusBadRequest},
		{"错误 kind", ts.URL + "/api/v1/backup/import", profiles.Bundle{Schema: 1, Kind: "other", Profiles: []profiles.BundleProfile{{Name: "x", Content: importedContent}}}, http.StatusBadRequest},
		{"空档案", ts.URL + "/api/v1/backup/import", profiles.Bundle{Schema: 1, Kind: profiles.BundleKind}, http.StatusBadRequest},
		{"空名称", ts.URL + "/api/v1/backup/import", profiles.Bundle{Schema: 1, Kind: profiles.BundleKind, Profiles: []profiles.BundleProfile{{Name: " ", Content: importedContent}}}, http.StatusBadRequest},
		{"坏模式", ts.URL + "/api/v1/backup/import?mode=wipe", bundle, http.StatusBadRequest},
		{"坏内容", ts.URL + "/api/v1/backup/import", profiles.Bundle{Schema: 1, Kind: profiles.BundleKind, Profiles: []profiles.BundleProfile{{Name: "x", Content: "proxies: []"}}}, http.StatusBadRequest},
	}
	for _, tc := range invalidCases {
		code, _ := postJSON(t, tc.url, tc.body)
		if code != tc.expect {
			t.Errorf("%s: code=%d want=%d", tc.name, code, tc.expect)
		}
	}
	_, listBody = getJSON(t, ts.URL+"/api/v1/profiles")
	list, _ = listBody["profiles"].([]any)
	if len(list) != 1 {
		t.Fatalf("非法导入后档案数=%d", len(list))
	}
}

func TestBackupWithoutProfileStore(t *testing.T) {
	s := New(Options{Core: mock.New(), Title: "test", Logger: discardLogger()})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	if code, _ := getJSON(t, ts.URL+"/api/v1/backup/export"); code != http.StatusNotImplemented {
		t.Fatalf("export code=%d", code)
	}
	if code, _ := postJSON(t, ts.URL+"/api/v1/backup/import", map[string]any{}); code != http.StatusNotImplemented {
		t.Fatalf("import code=%d", code)
	}
}
