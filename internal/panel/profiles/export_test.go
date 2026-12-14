package profiles

import (
	"encoding/json"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestDuplicateProfile(t *testing.T) {
	store := newFileStore(t)
	created, err := store.Create(Input{Name: "机场 A", Type: TypeRemote, URL: "https://example.com/sub?token=SECRET-URL", Content: []byte(testContent), Userinfo: "upload=1; download=2; total=3; expire=4"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	copied, err := store.Duplicate(created.ID)
	if err != nil {
		t.Fatalf("Duplicate: %v", err)
	}
	if copied.ID == created.ID {
		t.Fatalf("duplicate reused id %q", copied.ID)
	}
	if copied.SubPath == created.SubPath {
		t.Fatalf("duplicate reused token: %s", copied.SubPath)
	}
	if copied.Name != "机场 A (副本)" {
		t.Fatalf("name = %q", copied.Name)
	}
	if copied.NodeCount != created.NodeCount || copied.URL != created.URL || copied.Type != created.Type {
		t.Fatalf("duplicate metadata mismatch: %+v vs %+v", copied, created)
	}
	// 原始内容与副本独立：删除节点只影响副本
	if _, err := store.RemoveNode(copied.ID, "a"); err != nil {
		t.Fatalf("RemoveNode on copy: %v", err)
	}
	original, _ := store.Get(created.ID)
	if original.NodeCount != 2 {
		t.Fatalf("original changed: nodes=%d", original.NodeCount)
	}
	afterCopy, _ := store.Get(copied.ID)
	if afterCopy.NodeCount != 1 {
		t.Fatalf("copy not independent: nodes=%d", afterCopy.NodeCount)
	}
	// 副本写入磁盘后可重新读取
	reopened, err := NewFileStore(store.dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	list, _ := reopened.List()
	if len(list) != 2 {
		t.Fatalf("persisted profiles = %d, want 2", len(list))
	}
	// 不存在的 ID
	if _, err := store.Duplicate("p-missing"); err == nil || !strings.Contains(err.Error(), "订阅档案不存在") {
		t.Fatalf("missing duplicate err = %v", err)
	}
}

func TestExportAllNodes(t *testing.T) {
	store := newFileStore(t)
	first, err := store.Create(Input{Name: "档案一", Type: TypeManual, Content: []byte(testContent)})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = store.Create(Input{Name: "档案二", Type: TypeRemote, URL: "https://example.com/sub?token=SECRET-URL", Content: []byte("proxies:\n  - name: c\n    type: ss\n    server: 127.0.0.1\n    port: 8388\n    cipher: aes-128-gcm\n    password: secret\n")})
	if err != nil {
		t.Fatalf("Create 2: %v", err)
	}
	// YAML
	yamlOut, err := store.ExportAllNodes("yaml")
	if err != nil {
		t.Fatalf("ExportAllNodes yaml: %v", err)
	}
	text := string(yamlOut)
	if !strings.Contains(text, "kind: mirage-profiles-nodes") || !strings.Contains(text, "name: 档案一") || !strings.Contains(text, "name: 档案二") || !strings.Contains(text, "name: c") {
		t.Fatalf("yaml export missing fields:\n%s", text)
	}
	if strings.Contains(text, "SECRET-URL") || strings.Contains(text, "sub_token") || strings.Contains(text, "upload=") || strings.Contains(text, "proxy-groups") || strings.Contains(text, "rules:") {
		t.Fatalf("yaml export leaked non-node data:\n%s", text)
	}
	var parsed NodesExport
	if err := yaml.Unmarshal(yamlOut, &parsed); err != nil {
		t.Fatalf("yaml unmarshal: %v", err)
	}
	if parsed.Schema != 1 || parsed.Kind != NodesExportKind || len(parsed.Profiles) != 2 {
		t.Fatalf("export structure unexpected: %+v", parsed)
	}
	if len(parsed.Profiles[0].Proxies) != 2 || len(parsed.Profiles[0].Proxies[0].(map[string]any)) == 0 {
		t.Fatalf("proxies unexpected: %+v", parsed.Profiles[0].Proxies)
	}
	// JSON
	jsonOut, err := store.ExportAllNodes("json")
	if err != nil {
		t.Fatalf("ExportAllNodes json: %v", err)
	}
	var fromJSON struct {
		Schema   int    `json:"schema"`
		Kind     string `json:"kind"`
		Profiles []struct {
			Name    string           `json:"name"`
			Proxies []map[string]any `json:"proxies"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(jsonOut, &fromJSON); err != nil {
		t.Fatalf("json unmarshal: %v", err)
	}
	if fromJSON.Schema != 1 || len(fromJSON.Profiles) != 2 || len(fromJSON.Profiles[1].Proxies) != 1 {
		t.Fatalf("json export unexpected: %+v", fromJSON)
	}
	if strings.Contains(string(jsonOut), "SECRET-URL") || strings.Contains(string(jsonOut), first.ID) || strings.Contains(string(jsonOut), "sub_token") {
		t.Fatalf("json export leaked non-node data:\n%s", jsonOut)
	}
	// 非法格式
	if _, err := store.ExportAllNodes("xml"); err == nil || !strings.Contains(err.Error(), "不支持的导出格式") {
		t.Fatalf("bad format err = %v", err)
	}
}

func TestExportAllNodesEmptyStore(t *testing.T) {
	store := NewMock()
	// MockStore 自带示例档案，测试空仓库用 FileStore
	empty := newFileStore(t)
	out, err := empty.ExportAllNodes("json")
	if err != nil {
		t.Fatalf("ExportAllNodes: %v", err)
	}
	var parsed NodesExport
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if parsed.Profiles == nil || len(parsed.Profiles) != 0 {
		t.Fatalf("expected empty profiles array, got %+v", parsed.Profiles)
	}
	_ = store
}
