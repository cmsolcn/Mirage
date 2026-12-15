package fetch

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fixtureBody 读取合成订阅 fixture（结构参考 POC-1 实测输出，内容已脱敏）。
func fixtureBody(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("../testdata/subscription.sample.yaml")
	if err != nil {
		t.Fatalf("读取 fixture: %v", err)
	}
	return body
}

// newServer 启动一个 httptest 假面板。
func newServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchSuccess(t *testing.T) {
	body := fixtureBody(t)
	var gotUA atomic.Value

	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotUA.Store(r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.Header().Set("Profile-Update-Interval", "12")
		w.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=3; expire=0")
		_, _ = w.Write(body)
	})

	res, err := Fetch(context.Background(), Options{
		URL:       srv.URL + "/mihomo/SUBID",
		UserAgent: "mirage/test",
		Timeout:   2 * time.Second,
	})
	if err != nil {
		t.Fatalf("期望成功，得到错误: %v", err)
	}
	if string(res.Body) != string(body) {
		t.Errorf("响应体不一致：得到 %d 字节，期望 %d 字节", len(res.Body), len(body))
	}
	md := res.Metadata
	if md.StatusCode != http.StatusOK {
		t.Errorf("StatusCode = %d，期望 200", md.StatusCode)
	}
	if !strings.Contains(md.ContentType, "application/yaml") {
		t.Errorf("ContentType = %q，期望含 application/yaml", md.ContentType)
	}
	if md.ProfileUpdateIntervalHours != 12 {
		t.Errorf("ProfileUpdateIntervalHours = %d，期望 12", md.ProfileUpdateIntervalHours)
	}
	if md.SubscriptionUserinfo != "upload=1; download=2; total=3; expire=0" {
		t.Errorf("SubscriptionUserinfo = %q", md.SubscriptionUserinfo)
	}
	if md.ReceivedBytes != int64(len(body)) {
		t.Errorf("ReceivedBytes = %d，期望 %d", md.ReceivedBytes, len(body))
	}
	if ua, _ := gotUA.Load().(string); ua != "mirage/test" {
		t.Errorf("User-Agent = %q，期望 mirage/test", ua)
	}
}

func TestFetchStatusErrors(t *testing.T) {
	tests := []struct {
		name string
		code int
		kind ErrorKind
	}{
		{"401", http.StatusUnauthorized, Permanent},
		{"403", http.StatusForbidden, Permanent},
		{"404", http.StatusNotFound, Permanent},
		{"400", http.StatusBadRequest, Permanent},
		{"500", http.StatusInternalServerError, Temporary},
		{"503", http.StatusServiceUnavailable, Temporary},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.code)
			})
			_, err := Fetch(context.Background(), Options{
				URL: srv.URL, Timeout: 2 * time.Second, Retries: 0,
			})
			var fe *Error
			if !errors.As(err, &fe) {
				t.Fatalf("期望 *fetch.Error，得到 %v", err)
			}
			if fe.Kind != tc.kind {
				t.Errorf("Kind = %v，期望 %v（错误: %v）", fe.Kind, tc.kind, err)
			}
		})
	}
}

func TestFetchRetriesOn5xx(t *testing.T) {
	var attempts atomic.Int32
	srv := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, err := Fetch(context.Background(), Options{
		URL: srv.URL, Timeout: 2 * time.Second, Retries: 2, Backoff: time.Millisecond,
	})
	var fe *Error
	if !errors.As(err, &fe) || fe.Kind != Temporary {
		t.Fatalf("期望 Temporary 错误，得到 %v", err)
	}
	if got := attempts.Load(); got != 3 {
		t.Errorf("请求次数 = %d，期望 3（1 次 + 2 次重试）", got)
	}
}

func TestFetchNoRetryOn4xx(t *testing.T) {
	var attempts atomic.Int32
	srv := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	})

	_, err := Fetch(context.Background(), Options{
		URL: srv.URL, Timeout: 2 * time.Second, Retries: 2, Backoff: time.Millisecond,
	})
	var fe *Error
	if !errors.As(err, &fe) || fe.Kind != Permanent {
		t.Fatalf("期望 Permanent 错误，得到 %v", err)
	}
	if got := attempts.Load(); got != 1 {
		t.Errorf("请求次数 = %d，期望 1（4xx 不重试）", got)
	}
}

func TestFetchTimeoutTemporary(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte("proxies: []\n"))
	})

	start := time.Now()
	_, err := Fetch(context.Background(), Options{
		URL: srv.URL, Timeout: 30 * time.Millisecond, Retries: 1, Backoff: time.Millisecond,
	})
	var fe *Error
	if !errors.As(err, &fe) || fe.Kind != Temporary {
		t.Fatalf("期望 Temporary 错误，得到 %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("超时处理耗时 %v，期望 < 1s", elapsed)
	}
}

func TestFetchBodyTooLarge(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte(strings.Repeat("x", MaxBodyBytes+1)))
	})

	_, err := Fetch(context.Background(), Options{URL: srv.URL, Timeout: 5 * time.Second})
	var fe *Error
	if !errors.As(err, &fe) || fe.Kind != Permanent {
		t.Fatalf("期望 Permanent 错误，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "3 MiB") {
		t.Errorf("错误信息应提示大小上限，得到 %q", err.Error())
	}
}

func TestFetchHTMLErrorPage(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><body>login</body></html>"))
	})

	_, err := Fetch(context.Background(), Options{URL: srv.URL, Timeout: 2 * time.Second})
	var fe *Error
	if !errors.As(err, &fe) || fe.Kind != Permanent {
		t.Fatalf("期望 Permanent 错误，得到 %v", err)
	}
}

func TestFetchEmptyBody(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
	})

	_, err := Fetch(context.Background(), Options{URL: srv.URL, Timeout: 2 * time.Second})
	var fe *Error
	if !errors.As(err, &fe) || fe.Kind != Permanent {
		t.Fatalf("期望 Permanent 错误，得到 %v", err)
	}
}

func TestFetchInvalidIntervalIgnored(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Header().Set("Profile-Update-Interval", "not-a-number")
		_, _ = w.Write([]byte("proxies: []\n"))
	})

	res, err := Fetch(context.Background(), Options{URL: srv.URL, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("期望成功，得到错误: %v", err)
	}
	if res.Metadata.ProfileUpdateIntervalHours != 0 {
		t.Errorf("非法 interval 应为 0，得到 %d", res.Metadata.ProfileUpdateIntervalHours)
	}
}

func TestFetchDoesNotLeakSecret(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})

	// 路径中的 "SECRET-SUBID" 是敏感值，错误信息不得包含。
	_, err := Fetch(context.Background(), Options{
		URL: srv.URL + "/mihomo/SECRET-SUBID", Timeout: 2 * time.Second,
	})
	if err == nil {
		t.Fatal("期望错误，得到 nil")
	}
	if strings.Contains(err.Error(), "SECRET-SUBID") {
		t.Errorf("错误信息泄漏了 sub-id: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "/…") {
		t.Errorf("错误信息应含脱敏 URL，得到 %q", err.Error())
	}
}

// 测试证书使用固定日历有效期（2000–2100），留出数十年余量，避免依赖当前时刻附近的时间数据。
var (
	testCertValidNotBefore  = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	testCertValidNotAfter   = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	testCertPastNotBefore   = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	testCertPastNotAfter    = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	testCertFutureNotBefore = time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	testCertFutureNotAfter  = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
)

// testCA 是测试用证书颁发机构，密钥与证书均在测试运行时动态生成。
type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

// newTestCA 生成有效期覆盖 2000–2100 的测试 CA。
func newTestCA(t *testing.T) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("生成测试 CA 密钥: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Mirage Test CA"},
		NotBefore:             testCertValidNotBefore,
		NotAfter:              testCertValidNotAfter,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("生成测试 CA 证书: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("解析测试 CA 证书: %v", err)
	}
	return testCA{cert: cert, key: key}
}

// newLeaf 动态签发服务器证书；SAN 与有效期由调用方指定。
func (ca testCA) newLeaf(t *testing.T, notBefore, notAfter time.Time, dnsNames []string, ipAddresses []net.IP) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("生成测试服务器密钥: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(2),
		Subject:               pkix.Name{CommonName: "Mirage Test Server"},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dnsNames,
		IPAddresses:           ipAddresses,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatalf("签发测试服务器证书: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der, ca.cert.Raw}, PrivateKey: key}
}

func newCertPool(certs ...*x509.Certificate) *x509.CertPool {
	pool := x509.NewCertPool()
	for _, cert := range certs {
		pool.AddCert(cert)
	}
	return pool
}

// newTLSTestClient 返回只信任 roots 的 HTTPS 客户端，不读取系统根证书，避免环境与系统时间敏感数据干扰。
func newTLSTestClient(t *testing.T, roots *x509.CertPool) *http.Client {
	t.Helper()
	transport := &http.Transport{
		Proxy:             nil,
		TLSClientConfig:   &tls.Config{RootCAs: roots},
		DisableKeepAlives: true,
		ForceAttemptHTTP2: false,
	}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport}
}

// newTLSServer 启动使用给定证书的 httptest TLS 服务；证书校验失败时不会到达 handler。
func newTLSServer(t *testing.T, leaf tls.Certificate) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Errorf("TLS 校验失败时不应进入 HTTP handler")
		w.WriteHeader(http.StatusOK)
	}))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{leaf}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

// TestFetchTLSCertificateErrors 用动态生成的证书覆盖过期、尚未生效、未知颁发机构、主机名不匹配，
// 验证分类文案、Permanent（不重试）、错误链保留与 sub-id 脱敏。
func TestFetchTLSCertificateErrors(t *testing.T) {
	trustedCA := newTestCA(t)
	untrustedCA := newTestCA(t)
	trustedPool := newCertPool(trustedCA.cert)
	loopback := []net.IP{net.ParseIP("127.0.0.1")}

	tests := []struct {
		name        string
		leaf        tls.Certificate
		roots       *x509.CertPool
		wantKind    certificateErrorKind
		wantMessage string
		wantChain   any
	}{
		{
			name:        "expired",
			leaf:        trustedCA.newLeaf(t, testCertPastNotBefore, testCertPastNotAfter, nil, loopback),
			roots:       trustedPool,
			wantKind:    certErrorExpired,
			wantMessage: "TLS 证书已过期（请在上游面板续期证书，或检查本机系统时间）",
			wantChain:   &x509.CertificateInvalidError{},
		},
		{
			name:        "not-yet-valid",
			leaf:        trustedCA.newLeaf(t, testCertFutureNotBefore, testCertFutureNotAfter, nil, loopback),
			roots:       trustedPool,
			wantKind:    certErrorNotYetValid,
			wantMessage: "TLS 证书尚未生效（请检查本机系统时间或上游证书有效期）",
			wantChain:   &x509.CertificateInvalidError{},
		},
		{
			name:        "unknown-authority",
			leaf:        untrustedCA.newLeaf(t, testCertValidNotBefore, testCertValidNotAfter, nil, loopback),
			roots:       trustedPool,
			wantKind:    certErrorUnknownAuthority,
			wantMessage: "TLS 证书不受信任（自建面板请把 CA 加入系统信任库，或通过 SSL_CERT_FILE 指定）",
			wantChain:   &x509.UnknownAuthorityError{},
		},
		{
			name:        "hostname-mismatch",
			leaf:        trustedCA.newLeaf(t, testCertValidNotBefore, testCertValidNotAfter, []string{"other.example.com"}, nil),
			roots:       trustedPool,
			wantKind:    certErrorHostnameMismatch,
			wantMessage: "TLS 证书与主机名不匹配（检查订阅 URL 主机名与证书 SAN）",
			wantChain:   &x509.HostnameError{},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTLSServer(t, tc.leaf)
			const subID = "SECRET-SUBID-9f3a"
			_, err := Fetch(context.Background(), Options{
				URL:     srv.URL + "/mihomo/" + subID,
				Timeout: 3 * time.Second,
				Retries: 2,
				Backoff: time.Millisecond,
				Client:  newTLSTestClient(t, tc.roots),
			})
			var fe *Error
			if !errors.As(err, &fe) {
				t.Fatalf("期望 *fetch.Error，得到 %T: %v", err, err)
			}
			if fe.Kind != Permanent {
				t.Errorf("Kind = %v，期望 Permanent（错误: %v）", fe.Kind, err)
			}
			if !strings.Contains(fe.Message, tc.wantMessage) {
				t.Errorf("Message = %q，期望包含 %q", fe.Message, tc.wantMessage)
			}
			if strings.Contains(err.Error(), subID) {
				t.Errorf("错误信息泄漏了 sub-id: %q", err.Error())
			}
			if strings.Contains(err.Error(), "/mihomo/") {
				t.Errorf("错误信息泄漏了订阅路径: %q", err.Error())
			}
			if !strings.Contains(err.Error(), "/…") {
				t.Errorf("错误信息应含脱敏 URL，得到 %q", err.Error())
			}
			// 错误链必须保留：Fetch → Error.Err → *tls.CertificateVerificationError → x509 错误。
			if errors.Unwrap(fe) == nil {
				t.Error("Error.Err 不应为空（需保留 Unwrap 链）")
			}
			var uerr *url.Error
			if errors.As(fe.Err, &uerr) {
				t.Errorf("Error.Err 应已剥离 *url.Error（避免带出完整 URL），得到 %T", fe.Err)
			}
			var verifyErr *tls.CertificateVerificationError
			if !errors.As(err, &verifyErr) {
				t.Errorf("错误链应保留 *tls.CertificateVerificationError，得到 %v", err)
			}
			if !errors.As(err, tc.wantChain) {
				t.Errorf("错误链应保留底层 x509 错误（目标 %T），得到 %v", tc.wantChain, err)
			}
			if kind, ok := classifyCertificateError(fe.Err); !ok || kind != tc.wantKind {
				t.Errorf("classifyCertificateError(Error.Err) = (%v, %v)，期望 (%v, true)", kind, ok, tc.wantKind)
			}
			if !isCertificateError(fe.Err) {
				t.Error("isCertificateError(Error.Err) 应为 true")
			}
			if got := certificateErrorMessage(tc.wantKind); got != tc.wantMessage {
				t.Errorf("certificateErrorMessage(%v) = %q，期望 %q", tc.wantKind, got, tc.wantMessage)
			}
		})
	}
}

// TestClassifyCertificateError 表驱动覆盖纯分类函数、isCertificateError 与文案映射，
// 包括 *tls.CertificateVerificationError 与 *url.Error 包装。
func TestClassifyCertificateError(t *testing.T) {
	expiredCert := &x509.Certificate{NotBefore: testCertPastNotBefore, NotAfter: testCertPastNotAfter}
	notYetCert := &x509.Certificate{NotBefore: testCertFutureNotBefore, NotAfter: testCertFutureNotAfter}
	validCert := &x509.Certificate{NotBefore: testCertValidNotBefore, NotAfter: testCertValidNotAfter}
	tlsWrap := func(err error) error {
		return &tls.CertificateVerificationError{Err: err}
	}
	urlWrap := func(err error) error {
		return &url.Error{Op: "Get", URL: "https://panel.example.com/mihomo/SECRET-SUBID", Err: err}
	}

	tests := []struct {
		name        string
		err         error
		wantKind    certificateErrorKind
		wantOK      bool
		wantMessage string
	}{
		{"nil", nil, certErrorNone, false, ""},
		{"非证书错误", errors.New("dial tcp 127.0.0.1:443: connect: connection refused"), certErrorNone, false, ""},
		{"超时错误", context.DeadlineExceeded, certErrorNone, false, ""},
		{
			"证书过期",
			x509.CertificateInvalidError{Reason: x509.Expired, Cert: expiredCert, Detail: "current time 2026-12-15T10:00:00+08:00 is after 2001-01-01T00:00:00Z"},
			certErrorExpired, true, "TLS 证书已过期（请在上游面板续期证书，或检查本机系统时间）",
		},
		{
			"证书尚未生效（Go 1.24 Reason=Expired + 有效期窗口）",
			x509.CertificateInvalidError{Reason: x509.Expired, Cert: notYetCert, Detail: "current time 2026-12-15T10:00:00+08:00 is before 2099-01-01T00:00:00Z"},
			certErrorNotYetValid, true, "TLS 证书尚未生效（请检查本机系统时间或上游证书有效期）",
		},
		{
			"证书尚未生效（仅 Detail 文案）",
			x509.CertificateInvalidError{Reason: x509.Expired, Detail: "current time 2026-12-15T10:00:00+08:00 is before 2099-01-01T00:00:00Z"},
			certErrorNotYetValid, true, "TLS 证书尚未生效（请检查本机系统时间或上游证书有效期）",
		},
		{
			"未来 Go 新增 reason：按有效期窗口识别尚未生效",
			x509.CertificateInvalidError{Reason: x509.InvalidReason(99), Cert: notYetCert},
			certErrorNotYetValid, true, "TLS 证书尚未生效（请检查本机系统时间或上游证书有效期）",
		},
		{
			"其它 CertificateInvalidError",
			x509.CertificateInvalidError{Reason: x509.IncompatibleUsage, Cert: validCert},
			certErrorInvalid, true, "TLS 证书无效（请检查上游证书配置）",
		},
		{
			"未知颁发机构",
			x509.UnknownAuthorityError{Cert: validCert},
			certErrorUnknownAuthority, true, "TLS 证书不受信任（自建面板请把 CA 加入系统信任库，或通过 SSL_CERT_FILE 指定）",
		},
		{
			"主机名不匹配",
			x509.HostnameError{Certificate: validCert, Host: "127.0.0.1"},
			certErrorHostnameMismatch, true, "TLS 证书与主机名不匹配（检查订阅 URL 主机名与证书 SAN）",
		},
		{
			"tls 包装的过期",
			tlsWrap(x509.CertificateInvalidError{Reason: x509.Expired, Cert: expiredCert}),
			certErrorExpired, true, "TLS 证书已过期（请在上游面板续期证书，或检查本机系统时间）",
		},
		{
			"url.Error + tls 包装的未知颁发机构",
			urlWrap(tlsWrap(x509.UnknownAuthorityError{Cert: validCert})),
			certErrorUnknownAuthority, true, "TLS 证书不受信任（自建面板请把 CA 加入系统信任库，或通过 SSL_CERT_FILE 指定）",
		},
		{
			"url.Error 包装的主机名不匹配",
			urlWrap(x509.HostnameError{Certificate: validCert, Host: "127.0.0.1"}),
			certErrorHostnameMismatch, true, "TLS 证书与主机名不匹配（检查订阅 URL 主机名与证书 SAN）",
		},
		{
			"其它 tls 校验失败归为证书无效",
			tlsWrap(errors.New("x509: unhandled critical extension")),
			certErrorInvalid, true, "TLS 证书无效（请检查上游证书配置）",
		},
		{
			"url.Error 包装的非证书错误不误判",
			urlWrap(errors.New("dial tcp: i/o timeout")),
			certErrorNone, false, "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			kind, ok := classifyCertificateError(tc.err)
			if kind != tc.wantKind || ok != tc.wantOK {
				t.Errorf("classifyCertificateError = (%v, %v)，期望 (%v, %v)", kind, ok, tc.wantKind, tc.wantOK)
			}
			if got := isCertificateError(tc.err); got != tc.wantOK {
				t.Errorf("isCertificateError = %v，期望 %v", got, tc.wantOK)
			}
			if got := certificateErrorMessage(kind); got != tc.wantMessage {
				t.Errorf("certificateErrorMessage(%v) = %q，期望 %q", kind, got, tc.wantMessage)
			}
		})
	}
}
