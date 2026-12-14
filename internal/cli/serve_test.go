package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeFlagsValidation(t *testing.T) {
	var stderr bytes.Buffer
	if code := runServe([]string{"--unknown-flag"}, io.Discard, &stderr); code != ExitUsage {
		t.Errorf("未知参数退出码 = %d，期望 %d", code, ExitUsage)
	}
}

func TestServeRejectsUnsupportedCore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panel.yaml")
	if err := os.WriteFile(path, []byte("core:\n  kind: xray\n"), 0o600); err != nil {
		t.Fatalf("写入 panel.yaml: %v", err)
	}
	var stderr bytes.Buffer
	code := runServe([]string{"--panel-config", path}, io.Discard, &stderr)
	if code != ExitConfig {
		t.Errorf("退出码 = %d，期望 %d；stderr=%s", code, ExitConfig, stderr.String())
	}
	if !strings.Contains(stderr.String(), "xray") {
		t.Errorf("stderr 应说明 xray 未支持，得到 %q", stderr.String())
	}
}

func TestServeUsageListed(t *testing.T) {
	var stderr bytes.Buffer
	if code := Run(nil, strings.NewReader(""), io.Discard, &stderr); code != ExitUsage {
		t.Fatalf("无参数退出码 = %d", code)
	}
	if !strings.Contains(stderr.String(), "serve") {
		t.Errorf("usage 应包含 serve 子命令，得到 %q", stderr.String())
	}
}
