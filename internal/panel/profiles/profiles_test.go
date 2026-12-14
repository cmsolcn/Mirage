package profiles

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testContent = `proxies:
  - name: a
    type: vless
    server: 127.0.0.1
    port: 443
    uuid: 00000000-0000-0000-0000-000000000001
  - name: b
    type: trojan
    server: 127.0.0.1
    port: 443
    password: example
proxy-groups:
  - name: PROXY
    type: select
    proxies: [a, b]
rules:
  - MATCH,PROXY
`

func newFileStore(t *testing.T) *FileStore {
	t.Helper()
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	return store
}

func TestCreateGetListUpdateDelete(t *testing.T) {
	store := newFileStore(t)
	detail, err := store.Create(Input{Name: "  主订阅 ", Type: TypeManual, Content: []byte(testContent)})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !strings.HasPrefix(detail.ID, "p-") || len(detail.ID) != 10 {
		t.Fatalf("unexpected id %q", detail.ID)
	}
	if detail.NodeCount != 2 || len(detail.Nodes) != 2 || detail.Nodes[0].Name != "a" || detail.Nodes[1].Type != "trojan" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if detail.Name != "主订阅" {
		t.Fatalf("name not trimmed: %q", detail.Name)
	}
	token := strings.TrimPrefix(detail.SubPath, "/sub/")
	if len(token) != 32 {
		t.Fatalf("unexpected sub path %q", detail.SubPath)
	}
	if detail.IntervalHours != 12 {
		t.Fatalf("default interval = %d", detail.IntervalHours)
	}

	list, err := store.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %d, %v", len(list), err)
	}

	name := "改名"
	updated, err := store.Update(detail.ID, Update{Name: &name})
	if err != nil || updated.Name != "改名" {
		t.Fatalf("Update: %+v %v", updated, err)
	}

	if err := store.Delete(detail.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Get(detail.ID); err == nil {
		t.Fatalf("expected ErrNotFound after delete")
	}
}

func TestFileStorePersists(t *testing.T) {
	dir := t.TempDir()
	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	detail, err := store.Create(Input{Name: "persist", Type: TypeManual, Content: []byte(testContent)})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, detail.ID+".json"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("profile file mode = %o", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(dir)
	if err != nil || dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("store dir mode = %o, %v", dirInfo.Mode().Perm(), err)
	}

	reopened, err := NewFileStore(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, err := reopened.Get(detail.ID)
	if err != nil || got.NodeCount != 2 || got.SubPath != detail.SubPath {
		t.Fatalf("reloaded detail: %+v %v", got, err)
	}
}

func TestAddNodes(t *testing.T) {
	store := newFileStore(t)
	detail, err := store.Create(Input{Name: "nodes", Type: TypeManual, Content: []byte(testContent)})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	imported := `proxies:
  - name: c
    type: ss
    server: 127.0.0.1
    port: 8388
    cipher: aes-128-gcm
    password: example
`
	result, err := store.AddNodes(detail.ID, []byte(imported), false)
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}
	if result.Added != 1 || result.Replaced != 0 || result.NodeCount != 3 {
		t.Fatalf("unexpected result: %+v", result)
	}

	duplicate := "- name: a\n  type: vless\n  server: 127.0.0.1\n  port: 443\n"
	if _, err := store.AddNodes(detail.ID, []byte(duplicate), false); err == nil {
		t.Fatalf("expected ErrConflict")
	}
	replaceResult, err := store.AddNodes(detail.ID, []byte(duplicate), true)
	if err != nil {
		t.Fatalf("AddNodes replace: %v", err)
	}
	if replaceResult.Replaced != 1 || replaceResult.Added != 0 || replaceResult.NodeCount != 3 {
		t.Fatalf("unexpected replace result: %+v", replaceResult)
	}

	if _, err := store.AddNodes(detail.ID, []byte("proxies:\n  - name: x\n"), false); err == nil {
		t.Fatalf("expected invalid import error")
	}
}

func TestRemoveNodeExportAndSubscription(t *testing.T) {
	store := newFileStore(t)
	detail, err := store.Create(Input{Name: "export", Type: TypeManual, Content: []byte(testContent)})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := store.RemoveNode(detail.ID, "a")
	if err != nil || len(got.Nodes) != 1 || got.Nodes[0].Name != "b" {
		t.Fatalf("RemoveNode: %+v %v", got, err)
	}
	if _, err := store.RemoveNode(detail.ID, "missing"); err == nil {
		t.Fatalf("expected ErrNotFound")
	}

	yamlData, err := store.ExportNodes(detail.ID, "yaml")
	if err != nil || !strings.Contains(string(yamlData), "proxies:") {
		t.Fatalf("export yaml: %q %v", yamlData, err)
	}
	jsonData, err := store.ExportNodes(detail.ID, "json")
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(jsonData)), "[") {
		t.Fatalf("export json: %q %v", jsonData, err)
	}
	if _, err := store.ExportNodes(detail.ID, "xml"); err == nil {
		t.Fatalf("expected unsupported format error")
	}

	content, err := store.Subscription(detail.ID)
	if err != nil || !strings.Contains(string(content), "MATCH,PROXY") {
		t.Fatalf("Subscription: %v", err)
	}
	token := strings.TrimPrefix(detail.SubPath, "/sub/")
	byToken, err := store.ByToken(token)
	if err != nil || !bytesEqual(byToken, content) {
		t.Fatalf("ByToken: %v", err)
	}
	if _, err := store.ByToken(strings.Repeat("0", 32)); err == nil {
		t.Fatalf("expected not found for wrong token")
	}
}

func bytesEqual(a, b []byte) bool { return string(a) == string(b) }

func TestValidationErrors(t *testing.T) {
	cases := []string{
		"",
		"foo: bar\n",
		"proxies: []\n",
		"proxies:\n  - name: a\n    type: vless\n  - name: a\n    type: trojan\n",
		"proxies:\n  - name: a\n    server: 127.0.0.1\n",
	}
	for _, input := range cases {
		if _, _, err := parseContent([]byte(input)); err == nil {
			t.Fatalf("expected error for input %q", input)
		}
	}
	list, err := parseNodeList([]byte("- name: n1\n  type: ss\n  server: 127.0.0.1\n  port: 1\n  cipher: aes-128-gcm\n  password: x\n"))
	if err != nil || len(list) != 1 {
		t.Fatalf("parseNodeList bare array: %d %v", len(list), err)
	}
}

func TestFetchContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Header().Set("Content-Type", "application/yaml")
			_, _ = w.Write([]byte(testContent))
		case "/html":
			_, _ = w.Write([]byte("<!DOCTYPE html><html></html>"))
		case "/empty":
			_, _ = w.Write(nil)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	doer := server.Client()
	ctx := context.Background()
	content, err := FetchContent(ctx, FetchOptions{Doer: doer, URL: server.URL + "/ok", Timeout: time.Second})
	if err != nil || !strings.Contains(string(content), "proxies:") {
		t.Fatalf("FetchContent ok: %v", err)
	}
	if _, err := FetchContent(ctx, FetchOptions{Doer: doer, URL: server.URL + "/missing", Timeout: time.Second}); err == nil {
		t.Fatalf("expected error for 404")
	}
	if _, err := FetchContent(ctx, FetchOptions{Doer: doer, URL: server.URL + "/html", Timeout: time.Second}); err == nil {
		t.Fatalf("expected error for html")
	}
	if _, err := FetchContent(ctx, FetchOptions{Doer: doer, URL: server.URL + "/empty", Timeout: time.Second}); err == nil {
		t.Fatalf("expected error for empty body")
	}
	if _, err := FetchContent(ctx, FetchOptions{Doer: doer, URL: "ftp://example.com/x", Timeout: time.Second}); err == nil {
		t.Fatalf("expected error for non-http url")
	}
}
