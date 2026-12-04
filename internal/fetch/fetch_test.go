package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
