package configstore

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/cmsolcn/mirage/internal/validate"
)

// mockDefaultConfig 是 --mock-core 下的初始 live 配置（合法、可被 L1 通过）。
const mockDefaultConfig = `mixed-port: 17890
allow-lan: false
mode: rule
log-level: info

proxies:
  - name: mock-node
    type: socks5
    server: 127.0.0.1
    port: 1080

proxy-groups:
  - name: PROXY
    type: select
    proxies: [mock-node, DIRECT]

rules:
  - MATCH,PROXY
`

// MockStore 是 `--mock-core` 下的内存 Store：不接触真实文件与内核（P3 开发模式）。
type MockStore struct {
	mu      sync.Mutex
	path    string
	content string
	history []AuditEntry
	onStage func(string)
}

// SetOnStage 设置 apply 阶段回调（mock 模式用于 UI 进度演示）。
func (m *MockStore) SetOnStage(fn func(string)) { m.onStage = fn }

func (m *MockStore) stage(name string) {
	if m.onStage != nil {
		m.onStage(name)
	}
}

// NewMockStore 创建内存 Store。
func NewMockStore() *MockStore {
	return &MockStore{path: "(mock) mihomo-config.yaml", content: mockDefaultConfig}
}

// Read 返回内存中的当前配置。
func (m *MockStore) Read(ctx context.Context) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return Snapshot{Path: m.path, SHA256: shaHex([]byte(m.content)), Content: m.content}, nil
}

// Validate 只做 L1 校验（mock 模式没有真实内核）。
func (m *MockStore) Validate(ctx context.Context, content []byte) error {
	if err := validate.L1(content); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}

// Diff 返回与当前内存配置的差异。
func (m *MockStore) Diff(ctx context.Context, content []byte) (DiffResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return Diff([]byte(m.content), content), nil
}

// Apply 在内存中更新配置并记录审计（无重载/回滚，mock 模式用于 UI 开发）。
func (m *MockStore) Apply(ctx context.Context, content []byte, actor string) (ApplyResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	res := ApplyResult{Path: m.path}
	res.Diff = Diff([]byte(m.content), content)
	res.SHA256Before = shaHex([]byte(m.content))
	res.SHA256After = shaHex(content)
	if bytes.Equal([]byte(m.content), content) {
		res.Message = "内容未变化（no-op）"
		m.appendAudit(actor, "no-op", res, res.Message)
		return res, nil
	}
	m.stage("validating")
	if err := validate.L1(content); err != nil {
		err = fmt.Errorf("%w: %v", ErrInvalid, err)
		m.appendAudit(actor, "invalid", res, err.Error())
		return res, err
	}
	m.stage("writing")
	m.content = string(content)
	res.Applied = true
	res.Message = "已应用（mock 内存模式，未调用真实内核）"
	m.appendAudit(actor, "applied", res, res.Message)
	return res, nil
}

// History 返回内存审计记录（最近 limit 条）。
func (m *MockStore) History(ctx context.Context, limit int) ([]AuditEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 20
	}
	out := m.history
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	result := make([]AuditEntry, len(out))
	copy(result, out)
	return result, nil
}

func (m *MockStore) appendAudit(actor, result string, res ApplyResult, message string) {
	m.history = append(m.history, AuditEntry{
		Time:         time.Now().Format(time.RFC3339Nano),
		Actor:        actor,
		Action:       "apply",
		Result:       result,
		SHA256Before: res.SHA256Before,
		SHA256After:  res.SHA256After,
		DiffHash:     shaHex([]byte(res.Diff.Unified)),
		Message:      message,
	})
}
