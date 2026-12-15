package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const extraBaseYAML = `proxies:
  - name: base-node
    type: ss
    server: base.example.com
    port: 8388
    cipher: aes-128-gcm
    password: "base-secret"
proxy-groups:
  - name: PROXY
    type: select
    proxies: ["*"]
rules:
  - MATCH,PROXY
`

const extraFileYAML = `proxies:
  - name: extra-node
    type: ss
    server: extra.example.com
    port: 8388
    cipher: aes-128-gcm
    password: "extra-secret"
`

func TestApplyExtraProxiesAppendsAndDedupes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "extra.yaml")
	if err := os.WriteFile(path, []byte(extraFileYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	out, warns, err := applyExtraProxies([]byte(extraBaseYAML), path)
	if err != nil {
		t.Fatalf("applyExtraProxies: %v", err)
	}
	text := string(out)
	if !strings.Contains(text, "extra-node") || !strings.Contains(text, "base-node") {
		t.Fatalf("output missing nodes: %s", text)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "1") {
		t.Fatalf("warnings = %v", warns)
	}
	// 再应用一次同名节点应全部去重并保持字节不变。
	out2, warns2, err := applyExtraProxies(out, path)
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if string(out2) != text || len(warns2) != 0 {
		t.Fatalf("duplicate extra should be no-op; warns=%v", warns2)
	}
}

func TestApplyExtraProxiesNoPathOrMissingFileKeepsBytes(t *testing.T) {
	base := []byte(`proxies:
  - {name: base-node, type: ss, server: base.example.com, port: 8388, cipher: aes-128-gcm, password: "base-secret"}
`)
	for _, path := range []string{"", filepath.Join(t.TempDir(), "missing.yaml")} {
		out, warns, err := applyExtraProxies(base, path)
		if err != nil || len(warns) != 0 || string(out) != string(base) {
			t.Fatalf("path=%q err=%v warns=%v changed=%v", path, err, warns, string(out) != string(base))
		}
	}
}

func TestApplyExtraProxiesRejectsInvalidWithoutLeakingSecret(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.yaml")
	secret := "uuid-secret-11111111-2222-3333-4444-555555555555"
	if err := os.WriteFile(path, []byte("proxies: [\n  {name: bad, type: vless, password: \""+secret+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := applyExtraProxies([]byte(extraBaseYAML), path)
	if !errors.Is(err, ErrUpstream) {
		t.Fatalf("want ErrUpstream, got %v", err)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "bad") {
		t.Fatalf("error leaked node content: %v", err)
	}
}

func TestApplyExtraProxiesSkipsBaseDuplicate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "extra.yaml")
	dup := `proxies:
  - name: base-node
    type: ss
    server: dup.example.com
    port: 8388
    cipher: aes-128-gcm
    password: "dup-secret"
`
	if err := os.WriteFile(path, []byte(dup), 0o600); err != nil {
		t.Fatal(err)
	}
	base := []byte(extraBaseYAML)
	out, warns, err := applyExtraProxies(base, path)
	if err != nil || len(warns) != 0 || string(out) != string(base) {
		t.Fatalf("duplicate base name should keep bytes: err=%v warns=%v", err, warns)
	}
}
