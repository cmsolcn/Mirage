package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/panel/profiles"
)

const manualClash = `proxies:
  - name: manual-a
    type: ss
    server: manual.example.com
    port: 8388
    cipher: aes-128-gcm
    password: "manual-secret"
rules:
  - MATCH,DIRECT
`

const remoteClash = `proxies:
  - name: remote-a
    type: ss
    server: remote.example.com
    port: 8388
    cipher: aes-128-gcm
    password: "remote-secret"
rules:
  - MATCH,DIRECT
`

const importedNodesYAML = `proxies:
  - name: imported-b
    type: ss
    server: imported.example.com
    port: 8388
    cipher: aes-128-gcm
    password: "imported-secret"
`

func newExtraTestServer(t *testing.T) (*Server, profiles.Store, string, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := profiles.NewFileStore(filepath.Join(dir, "profiles"))
	if err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(dir, "state", "panel-extra-nodes.yaml")
	srv := New(Options{ProfileStore: store, ExtraNodesFile: extra})
	return srv, store, extra, filepath.Join(dir, "state", "panel-extra-manifest.json")
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func TestExtraNodesIncludesManualProfileOnStartup(t *testing.T) {
	dir := t.TempDir()
	store, err := profiles.NewFileStore(filepath.Join(dir, "profiles"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(profiles.Input{Name: "B", Type: profiles.TypeManual, Content: []byte(manualClash)}); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(dir, "state", "panel-extra-nodes.yaml")
	New(Options{ProfileStore: store, ExtraNodesFile: extra})
	text := mustRead(t, extra)
	if !strings.Contains(text, "manual-a") {
		t.Fatalf("extra nodes missing manual-a: %s", text)
	}
	info, err := os.Stat(extra)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("extra nodes mode = %v err=%v", info.Mode().Perm(), err)
	}
}

func TestExtraNodesManualCreateAndDeleteViaAPI(t *testing.T) {
	srv, _, extra, _ := newExtraTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	body, _ := json.Marshal(map[string]any{"name": "B", "type": "manual", "content": manualClash})
	resp, err := http.Post(ts.URL+"/api/v1/profiles", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status=%d", resp.StatusCode)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mustRead(t, extra), "manual-a") {
		t.Fatalf("extra nodes missing manual-a after create")
	}

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/profiles/"+created.ID, nil)
	del, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	del.Body.Close()
	if del.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status=%d", del.StatusCode)
	}
	if strings.Contains(mustRead(t, extra), "manual-a") {
		t.Fatalf("extra nodes still contains manual-a after delete: %s", mustRead(t, extra))
	}
}

func TestExtraNodesRemoteImportsTrackedAndRemoved(t *testing.T) {
	srv, store, extra, manifest := newExtraTestServer(t)
	remote, err := store.Create(profiles.Input{Name: "A", Type: profiles.TypeRemote, URL: "https://example.com/sub", Content: []byte(remoteClash)})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	addBody, _ := json.Marshal(map[string]any{"yaml": importedNodesYAML})
	resp, err := http.Post(ts.URL+"/api/v1/profiles/"+remote.ID+"/nodes", "application/json", bytes.NewReader(addBody))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("add nodes status=%d", resp.StatusCode)
	}
	text := mustRead(t, extra)
	if !strings.Contains(text, "imported-b") {
		t.Fatalf("extra nodes missing imported-b: %s", text)
	}
	if strings.Contains(text, "remote-a") {
		t.Fatalf("remote base node should not be in extra nodes: %s", text)
	}
	if !strings.Contains(mustRead(t, manifest), "imported-b") {
		t.Fatalf("manifest missing imported-b: %s", mustRead(t, manifest))
	}

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/profiles/"+remote.ID+"/nodes/imported-b", nil)
	del, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	del.Body.Close()
	if del.StatusCode != http.StatusOK {
		t.Fatalf("remove node status=%d", del.StatusCode)
	}
	if strings.Contains(mustRead(t, extra), "imported-b") {
		t.Fatalf("extra nodes still contains imported-b after remove")
	}
	if strings.Contains(mustRead(t, manifest), "imported-b") {
		t.Fatalf("manifest still contains imported-b after remove")
	}
}
