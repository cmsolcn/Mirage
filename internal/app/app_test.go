package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const testSources = `version: 1
source:
  url: "https://panel.example.com:2096/mihomo/SUBID"
`

func writeSources(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte(content), 0o600); err != nil {
		t.Fatalf("写入 sources.yaml: %v", err)
	}
}

func TestLoadInputsMissingDir(t *testing.T) {
	_, _, err := LoadInputs(Options{Dir: filepath.Join(t.TempDir(), "missing")})
	if !errors.Is(err, ErrNotExist) {
		t.Fatalf("期望 ErrNotExist，得到 %v", err)
	}
}

func TestLoadInputsEmptyDirOption(t *testing.T) {
	_, _, err := LoadInputs(Options{})
	if !errors.Is(err, ErrNotExist) {
		t.Fatalf("空 Dir 应为 ErrNotExist，得到 %v", err)
	}
}

func TestLoadInputsAppliesOverrides(t *testing.T) {
	dir := t.TempDir()
	writeSources(t, dir, testSources)

	set, warns, err := LoadInputs(Options{
		Dir:          dir,
		ConfigPath:   "/tmp/live.yaml",
		StateDir:     "/tmp/state",
		MihomoBinary: "/usr/local/bin/mihomo",
	})
	if err != nil {
		t.Fatalf("LoadInputs: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("不应有警告，得到 %v", warns)
	}
	if got := set.Sources.Mihomo.ConfigPath; got != "/tmp/live.yaml" {
		t.Errorf("ConfigPath = %q", got)
	}
	if got := set.Sources.State.Dir; got != "/tmp/state" {
		t.Errorf("State.Dir = %q", got)
	}
	if got := set.Sources.Mihomo.Binary; got != "/usr/local/bin/mihomo" {
		t.Errorf("Mihomo.Binary = %q", got)
	}
}

func TestLoadInputsKeepsDefaults(t *testing.T) {
	dir := t.TempDir()
	writeSources(t, dir, testSources)

	set, _, err := LoadInputs(Options{Dir: dir})
	if err != nil {
		t.Fatalf("LoadInputs: %v", err)
	}
	if got := set.Sources.Mihomo.ConfigPath; got != "/etc/mihomo/config.yaml" {
		t.Errorf("ConfigPath = %q，应使用 sources.yaml 默认值", got)
	}
	if got := set.Sources.State.Dir; got != "/var/lib/mirage" {
		t.Errorf("State.Dir = %q，应使用 sources.yaml 默认值", got)
	}
	if got := set.Sources.Mihomo.Binary; got != "mihomo" {
		t.Errorf("Mihomo.Binary = %q，应使用 sources.yaml 默认值", got)
	}
}

func TestLoadInputsInvalidSources(t *testing.T) {
	dir := t.TempDir()
	writeSources(t, dir, "version: 2\nsource:\n  url: \"https://panel.example.com/mihomo/x\"\n")

	_, _, err := LoadInputs(Options{Dir: dir})
	if err == nil {
		t.Fatal("非法 sources.yaml 应报错")
	}
	if errors.Is(err, ErrNotExist) {
		t.Fatalf("不应是 ErrNotExist，得到 %v", err)
	}
}
