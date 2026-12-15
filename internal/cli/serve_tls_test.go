package cli

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// writeTestCert 为 127.0.0.1 生成测试用自签证书文件（PEM，仅测试临时目录）。
func writeTestCert(t *testing.T, dir string) (certPath, keyPath string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("生成测试私钥: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("签发测试证书: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("编码测试私钥: %v", err)
	}
	certPath = filepath.Join(dir, "panel.crt")
	keyPath = filepath.Join(dir, "panel.key")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		t.Fatalf("写测试证书: %v", err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatalf("写测试私钥: %v", err)
	}
	return certPath, keyPath
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("申请临时端口: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// TestServeTLSLoadFailures 验证证书缺失/无效时启动即失败（配置类退出码 78），且不进入监听阶段。
func TestServeTLSLoadFailures(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := writeTestCert(t, dir)
	badCert := filepath.Join(dir, "bad.crt")
	if err := os.WriteFile(badCert, []byte("not a pem"), 0o644); err != nil {
		t.Fatalf("写坏证书: %v", err)
	}
	cases := []struct {
		name string
		body string
	}{
		{
			name: "missing files",
			body: "core:\n  kind: mock\ntls:\n  cert_file: " + filepath.Join(dir, "missing.crt") + "\n  key_file: " + filepath.Join(dir, "missing.key") + "\n",
		},
		{
			name: "invalid cert",
			body: "core:\n  kind: mock\ntls:\n  cert_file: " + badCert + "\n  key_file: " + keyPath + "\n",
		},
		{
			name: "mismatched key",
			body: "core:\n  kind: mock\ntls:\n  cert_file: " + certPath + "\n  key_file: " + badCert + "\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfgPath := filepath.Join(dir, "panel-"+strings.ReplaceAll(tc.name, " ", "-")+".yaml")
			if err := os.WriteFile(cfgPath, []byte(tc.body), 0o600); err != nil {
				t.Fatalf("写 panel.yaml: %v", err)
			}
			var stdout, stderr lockedBuffer
			code := runServe([]string{"--panel-config", cfgPath}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitConfig {
				t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitConfig, stderr.String())
			}
			got := stderr.String()
			if !strings.Contains(got, "加载 TLS 证书失败") {
				t.Errorf("stderr 应包含明确的 TLS 加载失败日志，得到 %q", got)
			}
			if strings.Contains(got, "面板启动") {
				t.Errorf("TLS 证书失败时不应进入监听/启动阶段，得到 %q", got)
			}
		})
	}
}

// TestServeTLSConfigErrors 验证 panelcfg 层 TLS 校验错误（仅证书或缺少 cookie_secure）启动即失败。
func TestServeTLSConfigErrors(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := writeTestCert(t, dir)
	users := filepath.Join(dir, "panel-users.yaml")
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "only cert",
			body: "core:\n  kind: mock\ntls:\n  cert_file: " + certPath + "\n",
			want: "tls.cert_file 与 tls.key_file 必须同时配置",
		},
		{
			name: "tls auth without cookie_secure",
			body: "core:\n  kind: mock\ntls:\n  cert_file: " + certPath + "\n  key_file: " + keyPath + "\nauth:\n  enabled: true\n  file: " + users + "\n",
			want: "cookie_secure",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfgPath := filepath.Join(dir, "cfg-"+strings.ReplaceAll(tc.name, " ", "-")+".yaml")
			if err := os.WriteFile(cfgPath, []byte(tc.body), 0o600); err != nil {
				t.Fatalf("写 panel.yaml: %v", err)
			}
			var stdout, stderr lockedBuffer
			code := runServe([]string{"--panel-config", cfgPath}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitConfig {
				t.Fatalf("退出码 = %d，期望 %d；stderr=%s", code, ExitConfig, stderr.String())
			}
			if got := stderr.String(); !strings.Contains(got, tc.want) {
				t.Errorf("stderr 应包含 %q，得到 %q", tc.want, got)
			}
		})
	}
}

// TestServeHTTPSStartsSchedulerAndStops 端到端验证：serve 读取 TLS 配置 → 原生 HTTPS 可访问 /healthz →
// 启动日志包含 scheme=https → 内置定时同步触发 → SIGTERM 后干净退出、调度器停止。
// 仅绑定 127.0.0.1 的临时端口，不触碰生产端口/真实环境。
func TestServeHTTPSStartsSchedulerAndStops(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := writeTestCert(t, dir)
	port := freePort(t)
	stateDir := filepath.Join(dir, "state")
	counter := filepath.Join(dir, "sched-runs.log")
	script := filepath.Join(dir, "fake-sync.sh")
	if err := os.WriteFile(script, []byte(fmt.Sprintf("#!/bin/sh\necho run >> '%s'\nexit 0\n", counter)), 0o755); err != nil {
		t.Fatalf("写假同步脚本: %v", err)
	}
	cfgPath := filepath.Join(dir, "panel.yaml")
	cfg := fmt.Sprintf("listen: 127.0.0.1:%d\ncore:\n  kind: mock\ntls:\n  cert_file: %s\n  key_file: %s\nsync:\n  state_dir: %s\n  run_command: [%q]\n  auto_interval: 80ms\n", port, certPath, keyPath, stateDir, script)
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatalf("写 panel.yaml: %v", err)
	}

	var stdout, stderr lockedBuffer
	done := make(chan int, 1)
	go func() { done <- runServe([]string{"--panel-config", cfgPath}, strings.NewReader(""), &stdout, &stderr) }()
	stopped := false
	t.Cleanup(func() {
		if stopped {
			return
		}
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	})

	// 等待 HTTPS /healthz 可用（自签证书仅测试中跳过校验）。
	client := &http.Client{
		Timeout:   2 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, // 测试用自签证书
	}
	healthURL := fmt.Sprintf("https://127.0.0.1:%d/healthz", port)
	deadline := time.Now().Add(5 * time.Second)
	var health map[string]string
	for time.Now().Before(deadline) {
		resp, err := client.Get(healthURL)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && json.Unmarshal(body, &health) == nil {
				break
			}
		}
		select {
		case code := <-done:
			t.Fatalf("serve 提前退出 code=%d stderr=%s", code, stderr.String())
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	if health["status"] != "ok" {
		t.Fatalf("HTTPS /healthz 未就绪: %v；stderr=%s", health, stderr.String())
	}

	// 等待内置调度器首次触发（80ms 间隔）。
	runs := 0
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(counter)
		if err == nil {
			runs = strings.Count(string(data), "run")
			if runs >= 1 {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if runs < 1 {
		t.Fatalf("内置定时同步未触发；stderr=%s", stderr.String())
	}

	logs := stderr.String()
	for _, want := range []string{"原生 HTTPS 已启用", "scheme=https", "内置定时同步已启用", "手动同步已启用"} {
		if !strings.Contains(logs, want) {
			t.Errorf("启动日志应包含 %q，得到 %q", want, logs)
		}
	}

	// 发送 SIGTERM，serve 应优雅退出并等待调度器停止。
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("发送 SIGTERM: %v", err)
	}
	select {
	case code := <-done:
		stopped = true
		if code != ExitOK {
			t.Fatalf("SIGTERM 后退出码 = %d，期望 %d；stderr=%s", code, ExitOK, stderr.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("SIGTERM 后 serve 未退出；stderr=%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "面板已停止") {
		t.Errorf("退出日志应包含 面板已停止，得到 %q", stderr.String())
	}
	if stdout.String() != "" {
		t.Errorf("serve 正常运行时 stdout 应为空，得到 %q", stdout.String())
	}
}
