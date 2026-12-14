package hub

import (
	"context"
	"testing"
	"time"
)

func TestPublishSubscribe(t *testing.T) {
	h := New[int](2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	first := h.Subscribe(ctx)
	second := h.Subscribe(ctx)
	if got := h.Subscribers(); got != 2 {
		t.Fatalf("Subscribers = %d，期望 2", got)
	}

	h.Publish(1)
	for _, sub := range []*Subscriber[int]{first, second} {
		select {
		case v := <-sub.C():
			if v != 1 {
				t.Errorf("收到 %d，期望 1", v)
			}
		case <-time.After(time.Second):
			t.Fatal("订阅者未收到事件")
		}
	}
}

func TestSlowSubscriberDropsOldest(t *testing.T) {
	h := New[int](1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	slow := h.Subscribe(ctx)

	// 缓冲区 1：连续发布 3 条，慢订阅者应只保留最新一条，且发布不阻塞。
	done := make(chan struct{})
	go func() {
		h.Publish(1)
		h.Publish(2)
		h.Publish(3)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Publish 被慢订阅者阻塞")
	}

	select {
	case v := <-slow.C():
		if v != 3 {
			t.Errorf("保留 %d，期望最新 3", v)
		}
	case <-time.After(time.Second):
		t.Fatal("未收到事件")
	}
}

func TestSubscribeCancelRemoves(t *testing.T) {
	h := New[string](1)
	ctx, cancel := context.WithCancel(context.Background())
	sub := h.Subscribe(ctx)
	if got := h.Subscribers(); got != 1 {
		t.Fatalf("Subscribers = %d，期望 1", got)
	}
	cancel()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if h.Subscribers() == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("取消后订阅者未移除")
	_ = sub
}
