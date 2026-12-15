package fetch

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestFetchHTMLDetectionBodyFirst 验证 HTML 判定以 body 为准：
// text/html 但 body 是 base64/URI/YAML 时放行；body 以 "<" 开头时拒绝（即使 Content-Type 不是 text/html）。
func TestFetchHTMLDetectionBodyFirst(t *testing.T) {
	plainURI := "vless://00000000-0000-0000-0000-000000000000@example.com:443?security=tls&sni=example.com#n\n"
	base64Body := base64.StdEncoding.EncodeToString([]byte(plainURI))
	cases := []struct {
		name        string
		contentType string
		body        string
		wantErr     bool
	}{
		{"text/html + base64 URI 列表放行", "text/html; charset=UTF-8", base64Body, false},
		{"text/html + 明文 URI 放行", "text/html; charset=utf-8", plainURI, false},
		{"text/html + Clash YAML 放行", "text/html", "proxies:\n  - name: n\n    type: ss\n", false},
		{"text/html + 真 HTML 拒绝", "text/html; charset=utf-8", "<!DOCTYPE html><html><body>login</body></html>", true},
		{"application/yaml + <html> 拒绝", "application/yaml", "<html><body>oops</body></html>", true},
		{"text/plain + <!doctype 拒绝", "text/plain", "  <!doctype html><html></html>", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", c.contentType)
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			res, err := Fetch(context.Background(), Options{URL: srv.URL, Retries: 0, Timeout: 2e9})
			if c.wantErr {
				var fe *Error
				if !errors.As(err, &fe) || fe.Kind != Permanent {
					t.Fatalf("期望 Permanent 错误，得到 %v", err)
				}
				if !bytes.Contains([]byte(fe.Message), []byte("HTML")) {
					t.Errorf("错误应说明 HTML: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("期望放行，得到 %v", err)
			}
			if !bytes.Equal(res.Body, []byte(c.body)) {
				t.Errorf("fetch 应返回原始字节（不做规范化）")
			}
			if res.Metadata.ReceivedBytes != int64(len(c.body)) {
				t.Errorf("ReceivedBytes = %d，期望 %d", res.Metadata.ReceivedBytes, len(c.body))
			}
		})
	}
}
