package auth

import (
	"testing"
	"time"
)

func TestLoginLimiterWindow(t *testing.T) {
	l := NewLoginLimiter()
	now := time.Unix(0, 0)
	l.SetClock(func() time.Time { return now })
	for i := 0; i < 10; i++ {
		if !l.Allow("1.2.3.4") {
			t.Fatalf("第 %d 次应允许", i+1)
		}
	}
	if l.Allow("1.2.3.4") {
		t.Fatal("窗口内超过 10 次应拒绝")
	}
	if !l.Allow("5.6.7.8") {
		t.Fatal("不同 IP 互不影响")
	}
	now = now.Add(61 * time.Second)
	if !l.Allow("1.2.3.4") {
		t.Fatal("窗口滑过后应恢复")
	}
}

func TestLoginLimiterLockout(t *testing.T) {
	l := NewLoginLimiter()
	now := time.Unix(0, 0)
	l.SetClock(func() time.Time { return now })
	for i := 0; i < 5; i++ {
		l.Allow("ip")
		l.RecordFailure("ip")
	}
	if !l.Locked("ip") {
		t.Fatal("5 次失败后应锁定")
	}
	if l.Allow("ip") {
		t.Fatal("锁定期内应拒绝")
	}
	now = now.Add(6 * time.Minute)
	if l.Locked("ip") {
		t.Fatal("锁定应过期")
	}
	l.RecordSuccess("ip")
	if l.Locked("ip") {
		t.Fatal("成功应清零")
	}
}
