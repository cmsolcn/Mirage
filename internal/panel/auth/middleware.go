package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

// CookieName 是会话 Cookie 名。
const CookieName = "mirage_session"

// userContextKey 是请求上下文里保存已认证用户名的键。
type userContextKey struct{}

// WithUser 把已认证用户名放入请求上下文（中间件与测试使用）。
func WithUser(ctx context.Context, username string) context.Context {
	return context.WithValue(ctx, userContextKey{}, username)
}

// UserFrom 从请求上下文取已认证用户名；未鉴权（本机直连）时返回 false。
func UserFrom(ctx context.Context) (string, bool) {
	name, ok := ctx.Value(userContextKey{}).(string)
	return name, ok && name != ""
}

// CSRFHeader 是非 GET 请求必须携带的 CSRF 头。
const CSRFHeader = "X-CSRF-Token"

// GuardConfig 是鉴权中间件配置。
type GuardConfig struct {
	Users        []User
	SessionTTL   time.Duration
	TOTP         bool
	CookieSecure bool
	Logger       *slog.Logger
}

// Guard 实现登录、会话、CSRF 与 API 保护。
type Guard struct {
	users        map[string]User
	sessions     *SessionStore
	limiter      *LoginLimiter
	totp         bool
	cookieSecure bool
	logger       *slog.Logger
	now          func() time.Time
	dummyHash    string
}

// NewGuard 构造鉴权中间件；Users 为空时仍可构造，但所有登录都会失败。
func NewGuard(cfg GuardConfig) *Guard {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	g := &Guard{
		users:        make(map[string]User, len(cfg.Users)),
		sessions:     NewSessionStore(cfg.SessionTTL),
		limiter:      NewLoginLimiter(),
		totp:         cfg.TOTP,
		cookieSecure: cfg.CookieSecure,
		logger:       logger,
		now:          time.Now,
	}
	for _, u := range cfg.Users {
		g.users[u.Username] = u
	}
	// 未知用户的常量时间兜底：先算一个合法哈希，避免明显的时间侧信道。
	if h, err := HashPasswordWith("dummy-password-for-timing", 16*1024, 1, 1); err == nil {
		g.dummyHash = h
	}
	return g
}

// SetClock 注入时钟（测试用）。
func (g *Guard) SetClock(now func() time.Time) {
	g.now = now
	g.sessions.SetClock(now)
	g.limiter.SetClock(now)
}

// Enabled 报告鉴权是否生效（Guard 非 nil 即生效）。
func (g *Guard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		switch {
		case r.URL.Path == "/api/v1/auth/login" && r.Method == http.MethodPost:
			g.handleLogin(w, r)
			return
		case r.URL.Path == "/api/v1/auth/session" && r.Method == http.MethodGet:
			g.handleSession(w, r)
			return
		case r.URL.Path == "/api/v1/auth/logout" && r.Method == http.MethodPost:
			g.handleLogout(w, r)
			return
		}
		sess, ok := g.sessionFromRequest(r)
		if !ok {
			writeAuthError(w, http.StatusUnauthorized, "未登录或会话已过期")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get(CSRFHeader)), []byte(sess.CSRF)) != 1 {
				g.audit("csrf rejected", r, "", false)
				writeAuthError(w, http.StatusForbidden, "CSRF 校验失败")
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" && !sameOrigin(origin, r.Host) {
				g.audit("origin rejected", r, sess.User, false)
				writeAuthError(w, http.StatusForbidden, "Origin 校验失败")
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), sess.User)))
	})
}

func (g *Guard) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !g.limiter.Allow(ip) {
		g.audit("login throttled", r, "", false)
		writeAuthError(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TOTP     string `json:"totp"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	user, exists := g.users[req.Username]
	hash := g.dummyHash
	if exists && user.PasswordHash != "" {
		hash = user.PasswordHash
	}
	ok, verifyErr := VerifyPassword(hash, req.Password)
	// argon2id 验证会临时分配约 64 MiB 内存；登录后立即归还给操作系统，
	// 避免面板常驻 RSS 在登录后长期偏高（登录频率低，代价可接受）。
	debug.FreeOSMemory()
	if !exists || verifyErr != nil || !ok {
		g.limiter.RecordFailure(ip)
		g.audit("login failed", r, req.Username, false)
		writeAuthError(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if g.totp && user.TOTPSecret != "" && !VerifyTOTP(user.TOTPSecret, req.TOTP, g.now()) {
		g.limiter.RecordFailure(ip)
		g.audit("totp failed", r, user.Username, false)
		writeAuthError(w, http.StatusUnauthorized, "TOTP 校验失败")
		return
	}
	g.limiter.RecordSuccess(ip)
	token, csrf, err := g.sessions.Create(user.Username)
	if err != nil {
		g.logger.Error("创建会话失败", "err", err)
		writeAuthError(w, http.StatusInternalServerError, "会话创建失败")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   g.cookieSecure,
	})
	g.audit("login ok", r, user.Username, true)
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"user":          user.Username,
		"csrf_token":    csrf,
		"expires_at":    g.now().Add(g.sessions.ttl),
	})
}

func (g *Guard) handleSession(w http.ResponseWriter, r *http.Request) {
	sess, ok := g.sessionFromRequest(r)
	if !ok {
		writeAuthError(w, http.StatusUnauthorized, "未登录或会话已过期")
		return
	}
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"user":          sess.User,
		"csrf_token":    sess.CSRF,
		"expires_at":    sess.ExpiresAt,
	})
}

func (g *Guard) handleLogout(w http.ResponseWriter, r *http.Request) {
	sess, ok := g.sessionFromRequest(r)
	if !ok {
		writeAuthError(w, http.StatusUnauthorized, "未登录或会话已过期")
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(CSRFHeader)), []byte(sess.CSRF)) != 1 {
		writeAuthError(w, http.StatusForbidden, "CSRF 校验失败")
		return
	}
	if cookie, err := r.Cookie(CookieName); err == nil {
		g.sessions.Delete(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	g.audit("logout", r, sess.User, true)
	w.WriteHeader(http.StatusNoContent)
}

func (g *Guard) sessionFromRequest(r *http.Request) (*Session, bool) {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return nil, false
	}
	return g.sessions.Get(cookie.Value)
}

func (g *Guard) audit(action string, r *http.Request, user string, ok bool) {
	level := slog.LevelInfo
	if !ok {
		level = slog.LevelWarn
	}
	g.logger.Log(r.Context(), level, "面板鉴权", "action", action, "user", user, "remote", clientIP(r), "ok", ok)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func sameOrigin(origin, host string) bool {
	origin = strings.TrimSuffix(origin, "/")
	scheme := "http://"
	if strings.HasPrefix(origin, "https://") {
		scheme = "https://"
	}
	return strings.TrimPrefix(origin, scheme) == host
}

func writeAuthError(w http.ResponseWriter, status int, msg string) {
	writeAuthJSON(w, status, map[string]string{"error": msg})
}

func writeAuthJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
