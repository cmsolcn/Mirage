package auth

import (
	"sync"
	"time"
)

// LoginLimiter 按来源 IP 限制登录尝试并做失败锁定。
type LoginLimiter struct {
	mu       sync.Mutex
	window   time.Duration
	limit    int
	maxFails int
	lockFor  time.Duration
	now      func() time.Time
	entries  map[string]*loginEntry
}

type loginEntry struct {
	windowStart time.Time
	attempts    int
	fails       int
	lockedUntil time.Time
}

// NewLoginLimiter 创建限流器：默认每分钟 10 次尝试、连续 5 次失败锁 5 分钟。
func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{
		window:   time.Minute,
		limit:    10,
		maxFails: 5,
		lockFor:  5 * time.Minute,
		now:      time.Now,
		entries:  make(map[string]*loginEntry),
	}
}

// SetClock 注入时钟（测试用）。
func (l *LoginLimiter) SetClock(now func() time.Time) { l.now = now }

// Allow 判断当前请求是否允许尝试登录；锁定或超限返回 false。
func (l *LoginLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entryLocked(key)
	now := l.now()
	if now.Before(e.lockedUntil) {
		return false
	}
	if now.Sub(e.windowStart) >= l.window {
		e.windowStart = now
		e.attempts = 0
	}
	if e.attempts >= l.limit {
		return false
	}
	e.attempts++
	return true
}

// RecordFailure 记录一次失败；达到阈值进入锁定。
func (l *LoginLimiter) RecordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entryLocked(key)
	e.fails++
	if e.fails >= l.maxFails {
		e.lockedUntil = l.now().Add(l.lockFor)
		e.fails = 0
	}
}

// RecordSuccess 登录成功后清零失败计数。
func (l *LoginLimiter) RecordSuccess(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entryLocked(key)
	e.fails = 0
}

// Locked 返回当前是否处于锁定期（测试/状态用）。
func (l *LoginLimiter) Locked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.now().Before(l.entryLocked(key).lockedUntil)
}

func (l *LoginLimiter) entryLocked(key string) *loginEntry {
	e, ok := l.entries[key]
	if !ok {
		e = &loginEntry{windowStart: l.now()}
		l.entries[key] = e
	}
	return e
}
