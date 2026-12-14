package auth

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

// Session 是登录后的服务端会话。
type Session struct {
	User      string
	CSRF      string
	ExpiresAt time.Time
}

// SessionStore 内存会话表（重启后全部失效）。
type SessionStore struct {
	mu       sync.Mutex
	ttl      time.Duration
	sessions map[string]*Session
	now      func() time.Time
}

// NewSessionStore 创建会话表；ttl 必须为正，否则默认 12 小时。
func NewSessionStore(ttl time.Duration) *SessionStore {
	if ttl <= 0 {
		ttl = 12 * time.Hour
	}
	return &SessionStore{ttl: ttl, sessions: make(map[string]*Session), now: time.Now}
}

// SetClock 注入时钟（测试用）。
func (s *SessionStore) SetClock(now func() time.Time) { s.now = now }

// Create 为 user 新建会话，返回 session token 与 CSRF token。
func (s *SessionStore) Create(user string) (string, string, error) {
	token, err := randomToken()
	if err != nil {
		return "", "", err
	}
	csrf, err := randomToken()
	if err != nil {
		return "", "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupLocked()
	s.sessions[token] = &Session{User: user, CSRF: csrf, ExpiresAt: s.now().Add(s.ttl)}
	return token, csrf, nil
}

// Get 返回有效会话；过期或不存在返回 ok=false。
func (s *SessionStore) Get(token string) (*Session, bool) {
	if token == "" {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[token]
	if !ok {
		return nil, false
	}
	if !sess.ExpiresAt.After(s.now()) {
		delete(s.sessions, token)
		return nil, false
	}
	return sess, true
}

// Delete 删除会话（登出）。
func (s *SessionStore) Delete(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
}

// Len 返回当前有效会话数（状态/测试用）。
func (s *SessionStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupLocked()
	return len(s.sessions)
}

func (s *SessionStore) cleanupLocked() {
	now := s.now()
	for token, sess := range s.sessions {
		if !sess.ExpiresAt.After(now) {
			delete(s.sessions, token)
		}
	}
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
