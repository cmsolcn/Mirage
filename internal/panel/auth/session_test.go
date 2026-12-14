package auth

import (
	"testing"
	"time"
)

func TestSessionCreateGetDelete(t *testing.T) {
	s := NewSessionStore(time.Hour)
	token, csrf, err := s.Create("admin")
	if err != nil || token == "" || csrf == "" || token == csrf {
		t.Fatalf("Create: token=%q csrf=%q err=%v", token, csrf, err)
	}
	sess, ok := s.Get(token)
	if !ok || sess.User != "admin" || sess.CSRF != csrf {
		t.Fatalf("Get 结果不对: %+v ok=%v", sess, ok)
	}
	if len(token) < 40 {
		t.Fatalf("token 太短: %d", len(token))
	}
	if s.Len() != 1 {
		t.Fatalf("会话数应为 1: %d", s.Len())
	}
	s.Delete(token)
	if _, ok := s.Get(token); ok {
		t.Fatal("删除后不应可读")
	}
	if _, ok := s.Get(""); ok {
		t.Fatal("空 token 不应可读")
	}
}

func TestSessionExpiry(t *testing.T) {
	now := time.Unix(1000, 0)
	s := NewSessionStore(time.Minute)
	s.SetClock(func() time.Time { return now })
	token, _, _ := s.Create("u")
	if _, ok := s.Get(token); !ok {
		t.Fatal("有效期内应可读")
	}
	now = now.Add(61 * time.Second)
	if _, ok := s.Get(token); ok {
		t.Fatal("过期后不应可读")
	}
	if s.Len() != 0 {
		t.Fatalf("过期会话应被清理: %d", s.Len())
	}
}

func TestSessionDefaultTTL(t *testing.T) {
	if NewSessionStore(0).ttl != 12*time.Hour {
		t.Fatal("ttl<=0 应默认 12h")
	}
}
