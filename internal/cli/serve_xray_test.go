//go:build xray

// 该文件仅在启用 `xray` build tag 时编译（`go test -tags xray ./...`）。
// 原因：默认构建下 xray 适配器返回 ErrNotCompiled，runServe 在初始化阶段即拒绝；
// xray 构建下适配器可正常初始化，必须验证流程继续走到后续配置校验，且不能像旧测试
// 那样在 xray 可用时仍尝试监听固定端口 8081/6060（生产面板可能正占用这些端口）。
// 这里使用不存在的 auth.file 让流程在面板监听前以 ExitConfig 终止：
// 不绑定任何端口、不访问真实环境、不依赖 sleep。
package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeXrayInitializesAndStopsAtAuthValidation(t *testing.T) {
	dir := t.TempDir()
	missingAuthFile := filepath.Join(dir, "users.yaml") // 故意不创建：auth.LoadUsers 必须失败
	cfgPath := filepath.Join(dir, "panel.yaml")
	cfg := "core:\n  kind: xray\n  api: 127.0.0.1:10085\nauth:\n  enabled: true\n  file: " + missingAuthFile + "\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatalf("写入 panel.yaml: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := runServe([]string{"--panel-config", cfgPath}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitConfig {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitConfig, stderr.String())
	}
	got := stderr.String()
	if !strings.Contains(got, "加载面板用户文件失败") {
		t.Errorf("应进行到用户文件加载校验并报错，得到 stderr=%q", got)
	}
	if strings.Contains(got, "未包含 Xray 支持") || strings.Contains(got, "初始化 Xray 适配器失败") {
		t.Errorf("xray 适配器应已成功初始化，得到 stderr=%q", got)
	}
	if strings.Contains(got, "面板启动") || strings.Contains(got, "address already in use") {
		t.Errorf("应在监听前终止，不得绑定 8081/6060；stderr=%q", got)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout 应为空，得到 %q", stdout.String())
	}
}
