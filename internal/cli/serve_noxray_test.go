//go:build !xray

// 该文件仅在默认构建（未启用 `xray` build tag）下编译：
// 默认构建的 xray 适配器是占位实现，core.kind=xray 必须在适配器初始化阶段被拒绝
// （ExitConfig 且 stderr 含 xray 提示）；-tags xray 构建下适配器可用，
// 对应行为由 serve_xray_test.go 覆盖。因此按构建标签拆分测试，避免 xray 构建
// 下沿用“xray 未编译”的假设而走到真实监听（生产面板可能占用 8081/6060）。
package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeRejectsUnsupportedCore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panel.yaml")
	if err := os.WriteFile(path, []byte("core:\n  kind: xray\n"), 0o600); err != nil {
		t.Fatalf("写入 panel.yaml: %v", err)
	}
	var stderr bytes.Buffer
	code := runServe([]string{"--panel-config", path}, strings.NewReader(""), io.Discard, &stderr)
	if code != ExitConfig {
		t.Errorf("退出码 = %d，期望 %d；stderr=%s", code, ExitConfig, stderr.String())
	}
	if !strings.Contains(stderr.String(), "xray") {
		t.Errorf("stderr 应说明 xray 未支持，得到 %q", stderr.String())
	}
	if strings.Contains(stderr.String(), "面板启动") {
		t.Errorf("默认构建应在监听前拒绝 xray，stderr=%q", stderr.String())
	}
}
