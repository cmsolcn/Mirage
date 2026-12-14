// Package hub 提供"单例上游流 → 多个下游订阅者"的广播原语（design D14）。
//
// 设计约束：
//   - 每个上游流只由面板启动一个 goroutine 读取；
//   - 每个订阅者有固定容量缓冲，满时丢弃最旧样本（不阻塞发布者，避免慢客户端拖垮全局）；
//   - 订阅在 context 取消时自动退订。
package hub

import (
	"context"
	"sync"
)

// DefaultBuffer 是单个订阅者的默认缓冲深度。
const DefaultBuffer = 4

// Subscriber 是一个下游订阅者。
type Subscriber[T any] struct {
	ch     chan T
	closed chan struct{}
	once   sync.Once
	hub    *Hub[T]
}

// C 返回只读事件通道。
func (s *Subscriber[T]) C() <-chan T { return s.ch }

// Close 退订并从 hub 移除。
func (s *Subscriber[T]) Close() {
	s.once.Do(func() {
		close(s.closed)
		s.hub.remove(s)
	})
}

// Hub 是类型化广播器。
type Hub[T any] struct {
	mu   sync.RWMutex
	subs map[*Subscriber[T]]struct{}
	buf  int
}

// New 创建广播器；buf<=0 时使用 DefaultBuffer。
func New[T any](buf int) *Hub[T] {
	if buf <= 0 {
		buf = DefaultBuffer
	}
	return &Hub[T]{subs: make(map[*Subscriber[T]]struct{}), buf: buf}
}

// Subscribe 注册订阅者，ctx 取消时自动退订。
func (h *Hub[T]) Subscribe(ctx context.Context) *Subscriber[T] {
	s := &Subscriber[T]{
		ch:     make(chan T, h.buf),
		closed: make(chan struct{}),
		hub:    h,
	}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	go func() {
		select {
		case <-ctx.Done():
			s.Close()
		case <-s.closed:
		}
	}()
	return s
}

func (h *Hub[T]) remove(s *Subscriber[T]) {
	h.mu.Lock()
	delete(h.subs, s)
	h.mu.Unlock()
}

// Publish 向所有订阅者非阻塞发布：缓冲满时丢弃最旧一条再写入。
func (h *Hub[T]) Publish(v T) {
	h.mu.RLock()
	subs := make([]*Subscriber[T], 0, len(h.subs))
	for s := range h.subs {
		subs = append(subs, s)
	}
	h.mu.RUnlock()

	for _, s := range subs {
		select {
		case s.ch <- v:
		default:
			// 丢弃最旧样本，保留最新视图。
			select {
			case <-s.ch:
			default:
			}
			select {
			case s.ch <- v:
			default:
			}
		}
	}
}

// Subscribers 返回当前订阅者数量（测试/诊断用）。
func (h *Hub[T]) Subscribers() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subs)
}
