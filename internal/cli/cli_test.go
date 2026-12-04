package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/config"
	"github.com/cmsolcn/mirage/internal/state"
)

const testSources = `version: 1
source:
  url: "https://panel.example.com:2096/mihomo/SUBID"
`

// writeInputFile 在输入目录中写入额外文件（如 overlay.yaml）。
func writeInputFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("写入 %s: %v", name, err)
	}
}

// runCLI 执行一次 CLI，返回退出码与 stdout/stderr。
func runCLI(args ...string) (code int, stdout, stderr string) {
	return runCLIWithStdin("", args...)
}

// runCLIWithStdin 允许为交互式命令（如 init）提供 stdin。
func runCLIWithStdin(stdin string, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = Run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

// inputDir 创建包含 sources.yaml 的临时输入目录。
func inputDir(t *testing.T, sources string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte(sources), 0o600); err != nil {
		t.Fatalf("写入 sources.yaml: %v", err)
	}
	return dir
}

// fixtureBody 读取合成订阅 fixture（结构参考 POC-1 实测输出，内容已脱敏）。
func fixtureBody(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("../testdata/subscription.sample.yaml")
	if err != nil {
		t.Fatalf("读取 fixture: %v", err)
	}
	return body
}

// cliController 是 mihomo external-controller 的 httptest 假实现。
type cliController struct {
	mu          sync.Mutex
	srv         *httptest.Server
	reloads     int
	failReloads int
}

func newCLIController(t *testing.T) *cliController {
	t.Helper()
	c := &cliController{}
	mux := http.NewServeMux()
	mux.HandleFunc("/configs", func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if c.failReloads > 0 {
			c.failReloads--
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		c.reloads++
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/version", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"meta":true,"version":"v1.19.34-test"}`))
	})
	c.srv = httptest.NewServer(mux)
	t.Cleanup(c.srv.Close)
	return c
}

func (c *cliController) addr() string { return strings.TrimPrefix(c.srv.URL, "http://") }

func (c *cliController) setFailReloads(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failReloads = n
}

func (c *cliController) reloadCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reloads
}

// syncFixture 是一次 sync 测试所需的输入目录、stub mihomo、假 controller 与临时 live 路径。
type syncFixture struct {
	dir      string
	live     string
	stateDir string
	stub     string
	ctl      *cliController
}

// newSyncFixture 用退出码 0 的 stub mihomo 创建输入目录。
func newSyncFixture(t *testing.T, rawURL string) syncFixture {
	t.Helper()
	return newSyncFixtureWithStub(t, rawURL, "#!/bin/sh\nexit 0\n", "3s")
}

// newSyncFixtureWithStub 允许自定义 stub 脚本与校验超时（用于失败/超时用例）。
func newSyncFixtureWithStub(t *testing.T, rawURL, script, validateTimeout string) syncFixture {
	t.Helper()
	dir := t.TempDir()
	stub := filepath.Join(t.TempDir(), "mihomo-stub")
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatalf("写入 stub mihomo: %v", err)
	}
	live := filepath.Join(t.TempDir(), "config.yaml")
	stateDir := filepath.Join(t.TempDir(), "state")
	sources := fmt.Sprintf(`version: 1
source:
  url: %q
  timeout: 2s
  retries: 0
mihomo:
  binary: %q
  config_path: %q
  group: ""
validate:
  timeout: %s
state:
  dir: %q
`, rawURL, stub, live, validateTimeout, stateDir)
	if err := os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte(sources), 0o600); err != nil {
		t.Fatalf("写入 sources.yaml: %v", err)
	}
	ctl := newCLIController(t)
	writeInputFile(t, dir, "overlay.yaml", fmt.Sprintf("mixed-port: 17890\nexternal-controller: %q\nsecret: test-secret\n", ctl.addr()))
	return syncFixture{dir: dir, live: live, stub: stub, ctl: ctl, stateDir: stateDir}
}

// writeOverlay 重写 overlay.yaml，保留 controller 配置（用于制造候选内容变化）。
func writeOverlay(t *testing.T, fx syncFixture, extra string) {
	t.Helper()
	writeInputFile(t, fx.dir, "overlay.yaml", fmt.Sprintf("external-controller: %q\nsecret: test-secret\n%s\n", fx.ctl.addr(), extra))
}

// newPanel 启动 httptest 假面板，返回其 URL 对应的 server。
func newPanel(t *testing.T, status int, headers map[string]string, body []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		if body != nil {
			_, _ = w.Write(body)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestNoArgs(t *testing.T) {
	code, _, stderr := runCLI()
	if code != ExitUsage {
		t.Errorf("退出码 = %d，期望 %d", code, ExitUsage)
	}
	if !strings.Contains(stderr, "用法") {
		t.Errorf("stderr 应包含用法说明，得到 %q", stderr)
	}
}

func TestHelp(t *testing.T) {
	code, stdout, _ := runCLI("help")
	if code != ExitOK {
		t.Errorf("退出码 = %d，期望 %d", code, ExitOK)
	}
	if !strings.Contains(stdout, "用法") {
		t.Errorf("stdout 应包含用法说明，得到 %q", stdout)
	}
}

func TestUnknownCommand(t *testing.T) {
	code, _, stderr := runCLI("frobnicate")
	if code != ExitUsage {
		t.Errorf("退出码 = %d，期望 %d", code, ExitUsage)
	}
	if !strings.Contains(stderr, "未知子命令") {
		t.Errorf("stderr 应提示未知子命令，得到 %q", stderr)
	}
}

func TestVersion(t *testing.T) {
	code, stdout, _ := runCLI("version")
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d", code, ExitOK)
	}
	for _, want := range []string{"mirage", "commit", "platform"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("version 输出缺少 %q:\n%s", want, stdout)
		}
	}
}

func TestSyncUnknownFlag(t *testing.T) {
	code, _, _ := runCLI("sync", "--nope")
	if code != ExitUsage {
		t.Errorf("退出码 = %d，期望 %d", code, ExitUsage)
	}
}

func TestSyncExtraArgs(t *testing.T) {
	code, _, stderr := runCLI("sync", "extra")
	if code != ExitUsage {
		t.Errorf("退出码 = %d，期望 %d", code, ExitUsage)
	}
	if !strings.Contains(stderr, "多余的参数") {
		t.Errorf("stderr 应提示多余参数，得到 %q", stderr)
	}
}

func TestSyncMissingDir(t *testing.T) {
	code, _, stderr := runCLI("sync", "--dir", filepath.Join(t.TempDir(), "missing"))
	if code != ExitOSErr {
		t.Errorf("退出码 = %d，期望 %d", code, ExitOSErr)
	}
	if !strings.Contains(stderr, "配置目录") {
		t.Errorf("stderr 应说明配置目录问题，得到 %q", stderr)
	}
}

func TestSyncInvalidSources(t *testing.T) {
	dir := inputDir(t, "version: 2\nsource:\n  url: \"https://panel.example.com/mihomo/x\"\n")
	code, _, stderr := runCLI("sync", "--dir", dir)
	if code != ExitDataErr {
		t.Errorf("退出码 = %d，期望 %d", code, ExitDataErr)
	}
	if !strings.Contains(stderr, "version 必须为 1") {
		t.Errorf("stderr 应包含校验错误，得到 %q", stderr)
	}
}

func TestSyncWritesLive(t *testing.T) {
	// M5：拉取 + 合并 + 补丁 + L1 + 内核校验 + 原子替换 live。
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixture(t, srv.URL)

	code, stdout, stderr := runCLI("sync", "--dir", fx.dir)
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	if stdout != "" {
		t.Errorf("非 dry-run 时 stdout 应为空，得到 %q", stdout)
	}
	if !strings.Contains(stderr, "live 配置已原子替换并热重载成功") {
		t.Errorf("stderr 应说明已热重载，得到 %q", stderr)
	}
	if fx.ctl.reloadCount() != 1 {
		t.Errorf("热重载调用 %d 次，期望 1", fx.ctl.reloadCount())
	}
	live, err := os.ReadFile(fx.live)
	if err != nil {
		t.Fatalf("读取 live: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(live, &doc); err != nil {
		t.Fatalf("live 不是合法 YAML: %v", err)
	}
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) != 2 {
		t.Errorf("live proxies = %#v，期望 2 个节点", doc["proxies"])
	}
	info, err := os.Stat(fx.live)
	if err != nil {
		t.Fatalf("stat live: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o640 {
		t.Errorf("live 权限 = %04o，期望 0640", perm)
	}
}

func TestSyncNoOp(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixture(t, srv.URL)

	if code, _, stderr := runCLI("sync", "--dir", fx.dir); code != ExitOK {
		t.Fatalf("首次 sync 失败：%d %s", code, stderr)
	}
	code, _, stderr := runCLI("sync", "--dir", fx.dir)
	if code != ExitOK {
		t.Fatalf("二次 sync 退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	if !strings.Contains(stderr, "no-op") {
		t.Errorf("stderr 应包含 no-op，得到 %q", stderr)
	}
	if fx.ctl.reloadCount() != 1 {
		t.Errorf("no-op 不应重载，实际调用 %d 次", fx.ctl.reloadCount())
	}
}

func TestSyncReloadFailureRollsBack(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixture(t, srv.URL)

	if code, _, stderr := runCLI("sync", "--dir", fx.dir); code != ExitOK {
		t.Fatalf("首次 sync 失败：%d %s", code, stderr)
	}
	writeOverlay(t, fx, "mixed-port: 7891")
	fx.ctl.setFailReloads(1) // 新配置被拒一次，回滚后的重载成功

	code, _, stderr := runCLI("sync", "--dir", fx.dir)
	if code != ExitTempFail {
		t.Fatalf("退出码 = %d，期望 %d（已回滚，临时失败）", code, ExitTempFail)
	}
	if !strings.Contains(stderr, "已回滚") {
		t.Errorf("stderr 应说明已回滚，得到 %q", stderr)
	}
}

func TestSyncRollbackFailed(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixture(t, srv.URL)

	if code, _, stderr := runCLI("sync", "--dir", fx.dir); code != ExitOK {
		t.Fatalf("首次 sync 失败：%d %s", code, stderr)
	}
	writeOverlay(t, fx, "mixed-port: 7891")
	fx.ctl.setFailReloads(10) // 新配置与回滚重载都失败

	code, _, stderr := runCLI("sync", "--dir", fx.dir)
	if code != ExitSoftware {
		t.Fatalf("退出码 = %d，期望 %d（回滚失败）", code, ExitSoftware)
	}
	if !strings.Contains(stderr, "回滚失败") {
		t.Errorf("stderr 应说明回滚失败，得到 %q", stderr)
	}
}

func TestSyncNoReload(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixture(t, srv.URL)

	code, _, stderr := runCLI("sync", "--dir", fx.dir, "--no-reload")
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	if !strings.Contains(stderr, "未热重载") {
		t.Errorf("stderr 应说明未热重载，得到 %q", stderr)
	}
	if fx.ctl.reloadCount() != 0 {
		t.Errorf("--no-reload 不应重载，实际调用 %d 次", fx.ctl.reloadCount())
	}
	if _, err := os.Stat(fx.live); err != nil {
		t.Errorf("--no-reload 应写入 live: %v", err)
	}
}

func TestSyncKernelFailureKeepsLive(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixtureWithStub(t, srv.URL, "#!/bin/sh\necho \"test failed: bad config\" >&2\nexit 1\n", "3s")

	old := []byte("mixed-port: 1\n")
	if err := os.WriteFile(fx.live, old, 0o640); err != nil {
		t.Fatalf("预写 live: %v", err)
	}
	code, _, stderr := runCLI("sync", "--dir", fx.dir)
	if code != ExitConfig {
		t.Errorf("退出码 = %d，期望 %d（内核校验失败）", code, ExitConfig)
	}
	if !strings.Contains(stderr, "内核校验") {
		t.Errorf("stderr 应说明内核校验失败，得到 %q", stderr)
	}
	got, _ := os.ReadFile(fx.live)
	if !bytes.Equal(got, old) {
		t.Errorf("内核校验失败后 live 必须保持不变，得到 %q", got)
	}
}

func TestSyncKernelTimeout(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixtureWithStub(t, srv.URL, "#!/bin/sh\nwhile :; do :; done\n", "200ms")

	code, _, stderr := runCLI("sync", "--dir", fx.dir)
	if code != ExitConfig {
		t.Errorf("退出码 = %d，期望 %d（内核校验超时）", code, ExitConfig)
	}
	if !strings.Contains(stderr, "超时") {
		t.Errorf("stderr 应说明超时，得到 %q", stderr)
	}
}

func TestSyncDryRunSuccess(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{
		"Content-Type":            "application/yaml; charset=utf-8",
		"Profile-Update-Interval": "12",
	}, body)
	fx := newSyncFixture(t, srv.URL)
	dir := fx.dir

	code, stdout, stderr := runCLI("sync", "--dir", dir, "--dry-run")
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("stdout 不是合法 YAML: %v", err)
	}
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) != 2 {
		t.Errorf("stdout proxies = %#v，期望 2 个节点", doc["proxies"])
	}
	if _, ok := doc["proxy-groups"]; !ok {
		t.Errorf("stdout 应包含 proxy-groups")
	}
	if !strings.Contains(stderr, "拉取订阅成功") {
		t.Errorf("stderr 应包含拉取摘要，得到 %q", stderr)
	}
}

func TestSyncDryRunOutputFile(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixture(t, srv.URL)
	dir := fx.dir
	out := filepath.Join(t.TempDir(), "candidate.yaml")

	code, stdout, stderr := runCLI("sync", "--dir", dir, "--dry-run", "--output", out)
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	if stdout != "" {
		t.Errorf("指定 --output 时 stdout 应为空，得到 %q", stdout)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("读取候选配置: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(got, &doc); err != nil {
		t.Fatalf("候选配置不是合法 YAML: %v", err)
	}
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) != 2 {
		t.Errorf("候选配置 proxies = %#v，期望 2 个节点", doc["proxies"])
	}
	info, err := os.Stat(out)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("候选配置权限 = %04o，期望 0600", perm)
	}
}

func TestSyncMergedOverlay(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixture(t, srv.URL)
	dir := fx.dir
	writeInputFile(t, dir, "overlay.yaml", `mixed-port: 7890
mode: rule
rules:
  - DOMAIN-SUFFIX,api.example.com,PROXY
  - MATCH,PROXY
`)

	code, stdout, stderr := runCLI("sync", "--dir", dir, "--dry-run")
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("stdout 不是合法 YAML: %v", err)
	}
	if doc["mixed-port"] != 7890 {
		t.Errorf("mixed-port = %#v，期望 7890（overlay 未生效）", doc["mixed-port"])
	}
	rules, _ := doc["rules"].([]any)
	if len(rules) < 2 || rules[0] != "DOMAIN-SUFFIX,api.example.com,PROXY" {
		t.Errorf("rules = %#v，期望 overlay 规则替换 base", doc["rules"])
	}
}

func TestSyncSemanticErrorOverlay(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixture(t, srv.URL)
	dir := fx.dir
	writeInputFile(t, dir, "overlay.yaml", "rules:\n  - MATCH,MISSING\n")

	code, _, stderr := runCLI("sync", "--dir", dir, "--dry-run")
	if code != ExitConfig {
		t.Errorf("退出码 = %d，期望 %d（悬空规则引用）", code, ExitConfig)
	}
	if !strings.Contains(stderr, "语义检查失败") {
		t.Errorf("stderr 应说明语义检查失败，得到 %q", stderr)
	}
}

func TestSyncUpstreamUnauthorized(t *testing.T) {
	srv := newPanel(t, http.StatusUnauthorized, nil, nil)
	fx := newSyncFixture(t, srv.URL)
	dir := fx.dir

	code, _, stderr := runCLI("sync", "--dir", dir, "--dry-run")
	if code != ExitUnavailable {
		t.Errorf("退出码 = %d，期望 %d；stderr=%s", code, ExitUnavailable, stderr)
	}
	if !strings.Contains(stderr, "订阅") {
		t.Errorf("stderr 应说明订阅不可用，得到 %q", stderr)
	}
}

func TestSyncUpstreamServerError(t *testing.T) {
	srv := newPanel(t, http.StatusInternalServerError, nil, nil)
	fx := newSyncFixture(t, srv.URL)
	dir := fx.dir

	code, _, stderr := runCLI("sync", "--dir", dir, "--dry-run")
	if code != ExitTempFail {
		t.Errorf("退出码 = %d，期望 %d；stderr=%s", code, ExitTempFail, stderr)
	}
}

func TestSyncUpstreamEmptyProxies(t *testing.T) {
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, []byte("proxy-groups: []\n"))
	fx := newSyncFixture(t, srv.URL)
	dir := fx.dir

	code, _, _ := runCLI("sync", "--dir", dir, "--dry-run")
	if code != ExitUnavailable {
		t.Errorf("退出码 = %d，期望 %d", code, ExitUnavailable)
	}
}

func TestSyncOutputRequiresDryRun(t *testing.T) {
	dir := inputDir(t, testSources)
	code, _, stderr := runCLI("sync", "--dir", dir, "--output", filepath.Join(t.TempDir(), "out.yaml"))
	if code != ExitUsage {
		t.Errorf("退出码 = %d，期望 %d", code, ExitUsage)
	}
	if !strings.Contains(stderr, "--dry-run") {
		t.Errorf("stderr 应说明 --output 需配合 --dry-run，得到 %q", stderr)
	}
}

func TestMissingInputDir(t *testing.T) {
	// 输入目录不存在时：本机环境/配置问题 → 71。
	missing := filepath.Join(t.TempDir(), "nope")
	for _, args := range [][]string{
		{"status", "--dir", missing},
		{"status", "--dir", missing, "--json"},
		{"rollback", "--dir", missing},
	} {
		code, _, _ := runCLI(args...)
		if code != ExitOSErr {
			t.Errorf("%v 退出码 = %d，期望 %d", args, code, ExitOSErr)
		}
	}
}

func TestInitInteractiveCancel(t *testing.T) {
	// 交互模式下 stdin 为空（EOF）→ 用法错误 64，且不留下文件。
	dir := filepath.Join(t.TempDir(), "mirage")
	code, _, _ := runCLIWithStdin("", "init", "--dir", dir)
	if code != ExitUsage {
		t.Errorf("退出码 = %d，期望 %d", code, ExitUsage)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("取消后不应创建目录，stat err = %v", err)
	}
}

// findProxy 在候选配置中查找 name 含 sub 的节点。
func findProxy(t *testing.T, doc map[string]any, sub string) map[string]any {
	t.Helper()
	proxies, _ := doc["proxies"].([]any)
	for _, item := range proxies {
		node, _ := item.(map[string]any)
		if name, _ := node["name"].(string); strings.Contains(name, sub) {
			return node
		}
	}
	t.Fatalf("候选配置中找不到 name 含 %q 的节点", sub)
	return nil
}

func TestSyncPatchApplied(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixture(t, srv.URL)
	dir := fx.dir
	writeInputFile(t, dir, "patches.yaml", `version: 1
patches:
  - match:
      name: node-c3d4
    set:
      flow: xtls-rprx-vision
`)

	code, stdout, stderr := runCLI("sync", "--dir", dir, "--dry-run")
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("stdout 不是合法 YAML: %v", err)
	}
	node := findProxy(t, doc, "node-c3d4")
	if node["flow"] != "xtls-rprx-vision" {
		t.Errorf("flow = %#v，期望补丁补齐", node["flow"])
	}
}

func TestSyncPatchConflict(t *testing.T) {
	body := fixtureBody(t)
	srv := newPanel(t, http.StatusOK, map[string]string{"Content-Type": "application/yaml"}, body)
	fx := newSyncFixture(t, srv.URL)
	dir := fx.dir
	writeInputFile(t, dir, "patches.yaml", `version: 1
patches:
  - match:
      name: node-a1b2
    set:
      type.nested: true
`)

	code, _, stderr := runCLI("sync", "--dir", dir, "--dry-run")
	if code != ExitConfig {
		t.Errorf("退出码 = %d，期望 %d（补丁运行时冲突）", code, ExitConfig)
	}
	if !strings.Contains(stderr, "补丁应用失败") {
		t.Errorf("stderr 应说明补丁失败，得到 %q", stderr)
	}
}

// stateFixture 是 init/status/rollback 测试的输入目录与假 controller。
type stateFixture struct {
	dir      string
	live     string
	stateDir string
	ctl      *cliController
}

// newStateFixture 写出带 live/state 路径的 sources.yaml 与假 controller。
func newStateFixture(t *testing.T) stateFixture {
	t.Helper()
	dir := t.TempDir()
	live := filepath.Join(dir, "live-config.yaml")
	stateDir := filepath.Join(dir, "state")
	ctl := newCLIController(t)
	sources := fmt.Sprintf(`version: 1
source:
  type: subscription
  url: "https://panel.example.com:2096/mihomo/FAKE"
  timeout: 2s
  retries: 0
mihomo:
  binary: "mihomo"
  config_path: %q
  group: ""
validate:
  timeout: 3s
state:
  dir: %q
`, live, stateDir)
	if err := os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte(sources), 0o600); err != nil {
		t.Fatalf("写入 sources.yaml: %v", err)
	}
	return stateFixture{dir: dir, live: live, stateDir: stateDir, ctl: ctl}
}

// writeLiveConfig 写一份含 external-controller/secret 的 live 配置。
func writeLiveConfig(t *testing.T, path, address string) {
	t.Helper()
	content := fmt.Sprintf("external-controller: %q\nsecret: test-secret\nproxies: []\n", address)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入 live 配置: %v", err)
	}
}

func TestInitNonInteractive(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mirage")
	code, stdout, stderr := runCLI("init", "--non-interactive", "--url", "https://panel.example.com:2096/mihomo/FAKE", "--dir", dir)
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	if !strings.Contains(stdout, "初始化完成") {
		t.Errorf("stdout 应包含初始化摘要，得到 %q", stdout)
	}
	set, warns, err := config.LoadAll(dir)
	if err != nil {
		t.Fatalf("生成的输入无法加载: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("生成输入有 warning: %v", warns)
	}
	if set.Sources.Source.URL != "https://panel.example.com:2096/mihomo/FAKE" {
		t.Errorf("订阅 URL = %q", set.Sources.Source.URL)
	}
	info, err := os.Stat(filepath.Join(dir, "sources.yaml"))
	if err != nil {
		t.Fatalf("stat sources: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("sources.yaml 权限 = %04o，期望 0600", perm)
	}
}

func TestInitInteractive(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mirage")
	code, _, stderr := runCLIWithStdin("https://panel.example.com:2096\nFAKE\n", "init", "--dir", dir)
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	set, _, err := config.LoadAll(dir)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	want := "https://panel.example.com:2096/mihomo/FAKE"
	if set.Sources.Source.URL != want {
		t.Errorf("URL = %q，期望 %q", set.Sources.Source.URL, want)
	}
}

func TestInitRefusesExisting(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mirage")
	args := []string{"init", "--non-interactive", "--url", "https://panel.example.com:2096/mihomo/FAKE", "--dir", dir}
	if code, _, stderr := runCLI(args...); code != ExitOK {
		t.Fatalf("首次 init 失败: %d %s", code, stderr)
	}
	code, _, stderr := runCLI(args...)
	if code != ExitDataErr {
		t.Errorf("重复 init 退出码 = %d，期望 %d", code, ExitDataErr)
	}
	if !strings.Contains(stderr, "已存在") {
		t.Errorf("stderr 应提示文件已存在，得到 %q", stderr)
	}
	forceArgs := append([]string{}, args...)
	forceArgs = append(forceArgs, "--force")
	if code, _, stderr := runCLI(forceArgs...); code != ExitOK {
		t.Errorf("--force 退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
}

func TestInitMissingURL(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mirage")
	code, _, stderr := runCLI("init", "--non-interactive", "--dir", dir)
	if code != ExitDataErr {
		t.Errorf("退出码 = %d，期望 %d", code, ExitDataErr)
	}
	if !strings.Contains(stderr, "初始化失败") {
		t.Errorf("stderr 应包含错误说明，得到 %q", stderr)
	}
}

func TestStatusHuman(t *testing.T) {
	fx := newStateFixture(t)
	writeLiveConfig(t, fx.live, fx.ctl.addr())
	st := &state.State{Schema: state.Schema, LastAttemptAt: "2026-12-04T10:00:00Z", LastSuccessAt: "2026-12-04T10:00:00Z", LastResult: state.ResultOK}
	if err := st.Save(fx.stateDir); err != nil {
		t.Fatalf("state.Save: %v", err)
	}

	code, stdout, stderr := runCLI("status", "--dir", fx.dir)
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	for _, want := range []string{"Mirage status", "last attempt:", "online (v1.19.34-test)", "subscription:"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout 缺少 %q:\n%s", want, stdout)
		}
	}
}

func TestStatusJSON(t *testing.T) {
	fx := newStateFixture(t)
	writeLiveConfig(t, fx.live, fx.ctl.addr())
	st := &state.State{Schema: state.Schema, LastResult: state.ResultOK, LastConfigSHA256: "abcdef0123456789"}
	if err := st.Save(fx.stateDir); err != nil {
		t.Fatalf("state.Save: %v", err)
	}

	code, stdout, _ := runCLI("status", "--dir", fx.dir, "--json")
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d", code, ExitOK)
	}
	var got state.State
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout 不是合法 JSON: %v\n%s", err, stdout)
	}
	if got.Schema != state.Schema || got.LastResult != state.ResultOK {
		t.Errorf("JSON 字段未对齐: %+v", got)
	}
}

func TestStatusWithoutState(t *testing.T) {
	fx := newStateFixture(t)
	code, stdout, stderr := runCLI("status", "--dir", fx.dir)
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	if !strings.Contains(stdout, "last attempt:   -") {
		t.Errorf("无状态时应显示占位符，得到:\n%s", stdout)
	}
}

func TestRollbackCommand(t *testing.T) {
	fx := newStateFixture(t)
	lastGood := fmt.Sprintf("external-controller: %q\nsecret: test-secret\nproxies: []\n", fx.ctl.addr())
	if err := os.MkdirAll(fx.stateDir, 0o700); err != nil {
		t.Fatalf("mkdir state: %v", err)
	}
	if err := os.WriteFile(state.LastGoodPath(fx.stateDir), []byte(lastGood), 0o600); err != nil {
		t.Fatalf("写入 last-good: %v", err)
	}

	code, stdout, stderr := runCLI("rollback", "--dir", fx.dir)
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	if !strings.Contains(stdout, "已回滚") {
		t.Errorf("stdout 应包含回滚结果，得到 %q", stdout)
	}
	got, err := os.ReadFile(fx.live)
	if err != nil {
		t.Fatalf("读取 live: %v", err)
	}
	if string(got) != lastGood {
		t.Errorf("live 未被 last-good 替换")
	}
}

func TestRollbackMissingLastGood(t *testing.T) {
	fx := newStateFixture(t)
	code, _, stderr := runCLI("rollback", "--dir", fx.dir)
	if code != ExitOSErr {
		t.Errorf("退出码 = %d，期望 %d", code, ExitOSErr)
	}
	if !strings.Contains(stderr, "回滚失败") {
		t.Errorf("stderr 应包含错误说明，得到 %q", stderr)
	}
}

func TestSyncNoReloadFailureKeepsLive(t *testing.T) {
	// design §7.3：--no-reload 且 live 已存在时，拉取/校验失败应退出 0 且不打印"已替换/已重载"。
	srv := newPanel(t, http.StatusInternalServerError, nil, nil)
	fx := newSyncFixture(t, srv.URL)
	old := []byte("mixed-port: 1\n")
	if err := os.WriteFile(fx.live, old, 0o640); err != nil {
		t.Fatalf("预写 live: %v", err)
	}

	code, _, stderr := runCLI("sync", "--dir", fx.dir, "--no-reload")
	if code != ExitOK {
		t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr)
	}
	if !strings.Contains(stderr, "live 保持不变") {
		t.Errorf("stderr 应说明 live 保持不变，得到 %q", stderr)
	}
	if strings.Contains(stderr, "已原子替换") {
		t.Errorf("失败路径不应打印 \"已原子替换\" 成功摘要，得到 %q", stderr)
	}
	got, _ := os.ReadFile(fx.live)
	if !bytes.Equal(got, old) {
		t.Errorf("live 必须保持不变，得到 %q", got)
	}
}

func TestReportErrorPermissionHint(t *testing.T) {
	var buf bytes.Buffer
	code := reportError(&buf, fmt.Errorf("读取 /etc/mirage/sources.yaml: %w", os.ErrPermission))
	if code != ExitDataErr {
		t.Errorf("退出码 = %d，期望 %d", code, ExitDataErr)
	}
	if !strings.Contains(buf.String(), "--dir") {
		t.Errorf("权限错误应提示以 root 运行或用 --dir，得到 %q", buf.String())
	}
}
