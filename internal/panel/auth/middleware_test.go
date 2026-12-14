package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func testGuard(t *testing.T, totp bool, secret string) *Guard {
	t.Helper()
	hash, err := HashPasswordWith("secret", 8*1024, 1, 1)
	if err != nil {
		t.Fatalf("生成哈希: %v", err)
	}
	users := []User{{Username: "admin", PasswordHash: hash, TOTPSecret: secret}}
	return NewGuard(GuardConfig{Users: users, SessionTTL: time.Hour, TOTP: totp})
}

func testHandler(g *Guard) http.Handler {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return g.Middleware(next)
}

func doLogin(t *testing.T, h http.Handler, body map[string]string) (*httptest.ResponseRecorder, map[string]any, *http.Cookie) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(raw))
	req.RemoteAddr = "127.0.0.1:5555"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var payload map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &payload)
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == CookieName {
			cookie = c
		}
	}
	return rec, payload, cookie
}

func TestMiddlewareDisabledPathsAndAuth(t *testing.T) {
	g := testGuard(t, false, "")
	h := testHandler(g)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录 API 应 401: %d", rec.Code)
	}

	rec, payload, cookie := doLogin(t, h, map[string]string{"username": "admin", "password": "wrong"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("错误密码应 401: %d", rec.Code)
	}
	if payload["error"] == nil {
		t.Fatal("错误响应应含 error")
	}

	rec, payload, cookie = doLogin(t, h, map[string]string{"username": "admin", "password": "secret"})
	if rec.Code != http.StatusOK || cookie == nil {
		t.Fatalf("登录成功应 200+cookie: code=%d cookie=%v", rec.Code, cookie)
	}
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie 属性不对: %+v", cookie)
	}
	csrf, _ := payload["csrf_token"].(string)
	if csrf == "" {
		t.Fatal("登录响应应含 csrf_token")
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("带会话 GET 应 200: %d", rec.Code)
	}

	// 非 GET 缺 CSRF → 403。
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/connections/x", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("缺 CSRF 应 403: %d", rec.Code)
	}

	// CSRF 正确 → 通过。
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/connections/x", nil)
	req.AddCookie(cookie)
	req.Header.Set(CSRFHeader, csrf)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("带 CSRF 应 200: %d", rec.Code)
	}

	// Origin 不匹配 → 403。
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/connections/x", nil)
	req.AddCookie(cookie)
	req.Header.Set(CSRFHeader, csrf)
	req.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("Origin 不匹配应 403: %d", rec.Code)
	}

	// session 查询。
	req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("session 应 200: %d", rec.Code)
	}

	// 登出。
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(cookie)
	req.Header.Set(CSRFHeader, csrf)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("登出应 204: %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("登出后应 401: %d", rec.Code)
	}
}

func TestMiddlewareThrottle(t *testing.T) {
	h := testHandler(testGuard(t, false, ""))
	for i := 0; i < 5; i++ {
		rec, _, _ := doLogin(t, h, map[string]string{"username": "admin", "password": "wrong"})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("第 %d 次应 401: %d", i+1, rec.Code)
		}
	}
	rec, _, _ := doLogin(t, h, map[string]string{"username": "admin", "password": "wrong"})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("连续失败后应 429: %d", rec.Code)
	}
}

func TestMiddlewareTOTP(t *testing.T) {
	g := testGuard(t, true, rfcSecret)
	g.SetClock(func() time.Time { return time.Unix(1111111111, 0) })
	h := testHandler(g)

	rec, _, _ := doLogin(t, h, map[string]string{"username": "admin", "password": "secret"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("TOTP 开启后无动态码应 401: %d", rec.Code)
	}
	rec, _, cookie := doLogin(t, h, map[string]string{"username": "admin", "password": "secret", "totp": "050471"})
	if rec.Code != http.StatusOK || cookie == nil {
		t.Fatalf("TOTP 正确应登录成功: %d", rec.Code)
	}
}
