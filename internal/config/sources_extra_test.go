package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSourcesExtraProxiesFile(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) string {
		p := filepath.Join(dir, "sources.yaml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	base := "version: 1\nsource:\n  type: subscription\n  nodes:\n    - \"vless://00000000-0000-0000-0000-000000000000@node.example.com:443?security=tls&sni=node.example.com#n\"\n  extra_proxies_file: \"/home/Mirage/state/panel-extra-nodes.yaml\"\nmihomo:\n  binary: \"/home/Mirage/bin/mihomo\"\n  config_path: \"/home/Mirage/mihomo/config.yaml\"\nstate:\n  dir: \"/home/Mirage/state\"\n"
	cfg, _, err := LoadSources(write(base))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Source.ExtraProxiesFile != "/home/Mirage/state/panel-extra-nodes.yaml" {
		t.Fatalf("extra file = %q", cfg.Source.ExtraProxiesFile)
	}

	rel := strings.Replace(base, "/home/Mirage/state/panel-extra-nodes.yaml", "state/panel-extra-nodes.yaml", 1)
	if _, _, err := LoadSources(write(rel)); err == nil || !strings.Contains(err.Error(), "extra_proxies_file") {
		t.Fatalf("relative path should fail, got %v", err)
	}
}
