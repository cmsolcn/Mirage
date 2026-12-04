package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeInput 在临时目录写入测试输入文件。
func writeInput(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入测试输入 %s: %v", name, err)
	}
	return path
}

const minimalSources = `version: 1
source:
  url: "https://panel.example.com:2096/mihomo/SUBID"
`

func TestLoadAllMinimal(t *testing.T) {
	dir := t.TempDir()
	writeInput(t, dir, "sources.yaml", minimalSources)

	set, warns, err := LoadAll(dir)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if set.Sources == nil {
		t.Fatal("Sources 不应为 nil")
	}
	if set.Overlay != nil {
		t.Errorf("缺少 overlay.yaml 时 Overlay 应为 nil，得到 %#v", set.Overlay)
	}
	if set.Patches != nil {
		t.Errorf("缺少 patches.yaml 时 Patches 应为 nil，得到 %#v", set.Patches)
	}
	if len(warns) != 0 {
		t.Errorf("不应有警告，得到 %v", warns)
	}
}

func TestLoadAllWithOptionalFiles(t *testing.T) {
	dir := t.TempDir()
	writeInput(t, dir, "sources.yaml", minimalSources)
	writeInput(t, dir, "overlay.yaml", "mixed-port: 7890\n")
	writeInput(t, dir, "patches.yaml", "version: 1\n")

	set, _, err := LoadAll(dir)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if set.Overlay == nil || set.Overlay.Raw["mixed-port"] == nil {
		t.Errorf("overlay 未正确加载: %#v", set.Overlay)
	}
	if set.Patches == nil {
		t.Error("patches 未正确加载")
	}
}

func TestLoadAllMissingSources(t *testing.T) {
	_, _, err := LoadAll(t.TempDir())
	if err == nil {
		t.Fatal("缺少 sources.yaml 时应报错")
	}
	if !strings.Contains(err.Error(), "sources.yaml") {
		t.Errorf("错误信息应包含文件名，得到 %q", err)
	}
}

func TestLoadAllPropagatesOverlayError(t *testing.T) {
	dir := t.TempDir()
	writeInput(t, dir, "sources.yaml", minimalSources)
	writeInput(t, dir, "overlay.yaml", "proxies: []\n")

	_, _, err := LoadAll(dir)
	if err == nil || !strings.Contains(err.Error(), "不允许出现") {
		t.Fatalf("应传播 overlay 错误，得到 %v", err)
	}
}
