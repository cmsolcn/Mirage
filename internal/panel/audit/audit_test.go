package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecordAndRecentOrder(t *testing.T) {
	log := New("", nil)
	for i := 0; i < 3; i++ {
		log.Record(Entry{Actor: "admin", Action: "action.test", Target: "t", Result: ResultOK, Detail: "d"})
	}
	log.Record(Entry{Action: "action.second"})
	entries := log.Recent(10)
	if len(entries) != 4 {
		t.Fatalf("len = %d, want 4", len(entries))
	}
	if entries[0].Action != "action.second" || entries[3].Action != "action.test" {
		t.Fatalf("order unexpected: %+v", entries)
	}
	// 零值补齐与默认值
	last := entries[0]
	if last.Actor != "local" || last.Result != ResultOK || last.Time == "" {
		t.Fatalf("defaults not filled: %+v", last)
	}
	// limit 生效
	if got := log.Recent(2); len(got) != 2 {
		t.Fatalf("limit len = %d", len(got))
	}
}

func TestRecordSanitizeTruncate(t *testing.T) {
	log := New("", nil)
	log.Record(Entry{
		Actor:  " admin ",
		Action: "profile.create",
		Target: strings.Repeat("t", 300),
		Detail: "第一行\n第二行\t第三行 " + strings.Repeat("长", 300),
		Result: "weird",
	})
	entry := log.Recent(1)[0]
	if entry.Actor != "admin" || entry.Result != ResultOK {
		t.Fatalf("normalize failed: %+v", entry)
	}
	if strings.ContainsAny(entry.Detail, "\n\t") {
		t.Fatalf("detail contains control chars: %q", entry.Detail)
	}
	if len([]rune(entry.Detail)) > MaxDetail || !strings.HasSuffix(entry.Detail, "…") {
		t.Fatalf("detail not truncated: %d", len([]rune(entry.Detail)))
	}
	if len([]rune(entry.Target)) > MaxTarget {
		t.Fatalf("target not truncated: %d", len([]rune(entry.Target)))
	}
}

func TestFilePersistenceAndReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "actions.jsonl")
	log := New(path, nil)
	log.Record(Entry{Actor: "admin", Action: "connection.close", Target: "mock-1", Detail: "ok"})
	log.Record(Entry{Actor: "admin", Action: "profile.create", Target: "p-1", Result: ResultError, Detail: "名称重复"})
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("audit file missing: %v", err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("audit file mode = %o, want 600", info.Mode().Perm())
	}
	raw, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(lines))
	}
	var parsed Entry
	if err := json.Unmarshal([]byte(lines[0]), &parsed); err != nil || parsed.Action != "connection.close" {
		t.Fatalf("line 0 invalid: %v %+v", err, parsed)
	}
	// 模拟重启：新 Log 实例从文件读取（新→旧）
	reloaded := New(path, nil)
	entries := reloaded.Recent(10)
	if len(entries) != 2 || entries[0].Action != "profile.create" || entries[1].Action != "connection.close" {
		t.Fatalf("reload entries unexpected: %+v", entries)
	}
	if entries[0].Result != ResultError {
		t.Fatalf("error result lost: %+v", entries[0])
	}
}

func TestRingCapAndEmpty(t *testing.T) {
	log := New("", nil)
	if got := log.Recent(5); len(got) != 0 {
		t.Fatalf("empty log returned %d", len(got))
	}
	for i := 0; i < RingSize+10; i++ {
		log.Record(Entry{Action: "a", Detail: "x"})
	}
	all := log.Recent(RingSize * 2)
	if len(all) != RingSize {
		t.Fatalf("ring size = %d, want %d", len(all), RingSize)
	}
}

func TestActorAndFixedClock(t *testing.T) {
	log := New("", nil)
	fixed := time.Date(2026, 12, 14, 23, 0, 0, 0, time.UTC)
	log.now = func() time.Time { return fixed }
	log.Record(Entry{Action: "a"})
	if got := log.Recent(1)[0].Time; got != "2026-12-14T23:00:00Z" {
		t.Fatalf("time = %q", got)
	}
}
