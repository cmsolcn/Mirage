package panel

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/mock"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// selfSignedCert 生成仅用于 127.0.0.1 测试的自签证书（内存形式，不落盘）。
func selfSignedCert(t *testing.T) tls.Certificate {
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
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("组装测试证书: %v", err)
	}
	return cert
}

func startApp(t *testing.T, opts Options) (*App, chan error, context.CancelFunc) {
	t.Helper()
	app, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- app.Run(ctx) }()
	select {
	case <-app.Ready():
	case err := <-errCh:
		cancel()
		t.Fatalf("App.Run 提前退出: %v", err)
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatalf("等待 App 就绪超时")
	}
	return app, errCh, cancel
}

func stopApp(t *testing.T, errCh chan error, cancel context.CancelFunc) {
	t.Helper()
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("App.Run 返回错误: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("App.Run 未在超时内停止")
	}
}

// TestAppTLS 验证原生 HTTPS：注入自签证书 + 127.0.0.1:0，HTTPS 可访问 /healthz，明文 HTTP 不被接受。
func TestAppTLS(t *testing.T) {
	cert := selfSignedCert(t)
	app, errCh, cancel := startApp(t, Options{
		Listen: "127.0.0.1:0",
		TLS:    &cert,
		Title:  "test",
		Core:   mock.New(),
		Logger: quietLogger(),
	})
	defer stopApp(t, errCh, cancel)

	if app.Scheme() != "https" {
		t.Errorf("Scheme() = %q，期望 https", app.Scheme())
	}
	addr := app.Addr()
	if addr == "" || addr == "127.0.0.1:0" {
		t.Fatalf("Addr() 应返回实际监听地址，得到 %q", addr)
	}

	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, // 测试用自签证书
	}
	resp, err := client.Get("https://" + addr + "/healthz")
	if err != nil {
		t.Fatalf("HTTPS GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HTTPS /healthz status = %d，期望 200", resp.StatusCode)
	}
	if resp.TLS == nil {
		t.Fatal("响应应经 TLS 连接")
	}
	body, _ := io.ReadAll(resp.Body)
	if !contains(string(body), "\"status\":\"ok\"") {
		t.Errorf("healthz body = %q", body)
	}

	// 同一端口上的明文 HTTP 不应被当作正常页面处理。
	plain := &http.Client{Timeout: 3 * time.Second}
	plainResp, err := plain.Get("http://" + addr + "/healthz")
	if err == nil {
		plainResp.Body.Close()
		if plainResp.StatusCode == http.StatusOK {
			t.Errorf("明文 HTTP 不应得到 200（说明未启用 TLS）")
		}
	}
}

// TestAppHTTPUnchanged 验证未配置 TLS 时行为不变（明文 HTTP，Scheme=http）。
func TestAppHTTPUnchanged(t *testing.T) {
	app, errCh, cancel := startApp(t, Options{
		Listen: "127.0.0.1:0",
		Title:  "test",
		Core:   mock.New(),
		Logger: quietLogger(),
	})
	defer stopApp(t, errCh, cancel)

	if app.Scheme() != "http" {
		t.Errorf("Scheme() = %q，期望 http", app.Scheme())
	}
	resp, err := http.Get("http://" + app.Addr() + "/healthz")
	if err != nil {
		t.Fatalf("HTTP GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HTTP /healthz status = %d，期望 200", resp.StatusCode)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
