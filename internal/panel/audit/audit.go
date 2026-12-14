// Package audit 记录面板写操作审计（O4/F5）：内存保留最近条目，配置了路径时
// 追加 JSONL 文件（0600）。审计不记录凭据与配置内容，调用方只传动作/对象/摘要。
package audit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// RingSize 是内存/返回列表保留的最大条数。
	RingSize = 200
	// MaxDetail 是 detail 字段最大字符数（超出截断）。
	MaxDetail = 200
	// MaxTarget 是 target 字段最大字符数。
	MaxTarget = 120
	// ResultOK 表示操作成功。
	ResultOK = "ok"
	// ResultError 表示操作失败。
	ResultError = "error"
)

// Entry 是一条写操作审计记录（不含请求体、凭据与配置内容）。
type Entry struct {
	Time   string `json:"time"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Target string `json:"target,omitempty"`
	Result string `json:"result"`
	Detail string `json:"detail,omitempty"`
}

// Log 是写操作审计日志：内存环形缓冲 + 可选 JSONL 文件追加。
type Log struct {
	mu     sync.Mutex
	path   string
	ring   []Entry
	now    func() time.Time
	logger *slog.Logger
}

// New 创建审计日志；path 为空时仅内存保留（mock 模式），非空时追加写入
// `<path>`（建议 `<history_dir>/actions.jsonl`，目录不存在时自动创建但不会
// 放宽已有目录权限）。logger 为 nil 时使用 slog.Default。
func New(path string, logger *slog.Logger) *Log {
	if logger == nil {
		logger = slog.Default()
	}
	return &Log{path: strings.TrimSpace(path), logger: logger, now: time.Now}
}

// Path 返回磁盘审计文件路径（未启用磁盘时为 ""）。
func (l *Log) Path() string { return l.path }

// Record 追加一条审计记录。始终写入内存环形缓冲；配置了文件时 best-effort
// 追加 JSONL（失败只记 debug 日志，不影响调用方的写操作结果）。
// 零值字段会被补齐：Time=当前时间、Actor=local、Action=unknown、Result=ok。
func (l *Log) Record(entry Entry) {
	now := l.now().UTC().Format(time.RFC3339)
	if strings.TrimSpace(entry.Time) == "" {
		entry.Time = now
	}
	entry.Actor = sanitize(entry.Actor, 64)
	if entry.Actor == "" {
		entry.Actor = "local"
	}
	entry.Action = sanitize(entry.Action, 64)
	if entry.Action == "" {
		entry.Action = "unknown"
	}
	entry.Target = sanitize(entry.Target, MaxTarget)
	entry.Result = sanitize(entry.Result, 16)
	if entry.Result != ResultError {
		entry.Result = ResultOK
	}
	entry.Detail = sanitize(entry.Detail, MaxDetail)

	l.mu.Lock()
	defer l.mu.Unlock()
	l.ring = append(l.ring, entry)
	if len(l.ring) > RingSize {
		l.ring = l.ring[len(l.ring)-RingSize:]
	}
	if l.path == "" {
		return
	}
	if err := appendLine(l.path, entry); err != nil {
		l.logger.Debug("写操作审计写入失败", "path", l.path, "error", err)
	}
}

// Recent 返回最近 limit 条记录（新→旧）。limit<=0 时默认 50，最大 RingSize。
// 优先读取磁盘文件（重启后仍可见）；读取失败或无文件时回退到内存缓冲。
func (l *Log) Recent(limit int) []Entry {
	if limit <= 0 {
		limit = 50
	}
	if limit > RingSize {
		limit = RingSize
	}
	if l.path != "" {
		if entries, err := readRecent(l.path, limit); err == nil && len(entries) > 0 {
			return entries
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	ring := l.ring
	if len(ring) == 0 {
		return []Entry{}
	}
	start := len(ring) - limit
	if start < 0 {
		start = 0
	}
	out := make([]Entry, 0, len(ring)-start)
	for i := len(ring) - 1; i >= start; i-- {
		out = append(out, ring[i])
	}
	return out
}

// appendLine 追加一行 JSONL（0600，目录自动创建）。
func appendLine(path string, entry Entry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := file.Chmod(0o600); err != nil {
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		return err
	}
	return file.Sync()
}

// readRecent 从 JSONL 文件尾部读取最近 limit 条（新→旧）。
func readRecent(path string, limit int) ([]Entry, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	entries := make([]Entry, 0, limit)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry Entry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		entries = append(entries, entry)
		if len(entries) > limit {
			entries = entries[1:]
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- {
		out = append(out, entries[i])
	}
	return out, nil
}

// sanitize 清理单行文本并截断到 max 个字符（按 rune）。
func sanitize(value string, max int) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	replacer := strings.NewReplacer("\r", " ", "\n", " ", "\t", " ")
	value = replacer.Replace(value)
	runes := []rune(value)
	if len(runes) > max {
		return string(runes[:max-1]) + "…"
	}
	return value
}

// String 便于调试输出（不用于持久化）。
func (e Entry) String() string {
	return fmt.Sprintf("%s %s %s %s %s", e.Time, e.Actor, e.Action, e.Result, e.Target)
}
