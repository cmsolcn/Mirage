package state

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	dir := t.TempDir()
	st, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Schema != Schema {
		t.Errorf("Schema = %d，期望 %d", st.Schema, Schema)
	}
	if st.ReloadPending {
		t.Error("默认 ReloadPending 应为 false")
	}
	if st.LastResult != "" {
		t.Errorf("LastResult = %q，期望空", st.LastResult)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := &State{
		Schema:           Schema,
		LastAttemptAt:    "2026-12-04T10:00:00Z",
		LastSuccessAt:    "2026-12-04T10:00:01Z",
		LastResult:       ResultOK,
		LastError:        "",
		LastConfigSHA256: "abc123",
		LastGoodSHA256:   "abc123",
		ReloadPending:    false,
		Source:           SourceInfo{HTTPStatus: 200, ProfileUpdateIntervalHours: 12, SubscriptionUserinfoRaw: "upload=1; download=2", ProxyCount: 3},
		Controller:       ControllerInfo{Address: "127.0.0.1:9090", Version: "v1.19.34"},
		Mihomo:           MihomoInfo{Binary: "/usr/bin/mihomo", ValidateOK: true},
	}
	if err := want.Save(dir); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round-trip 不一致\n got=%+v\nwant=%+v", got, want)
	}
}

func TestSaveFileModeAndNoTempResidue(t *testing.T) {
	dir := t.TempDir()
	st := &State{Schema: Schema}
	if err := st.Save(dir); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(StatePath(dir))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("state.json 权限 = %04o，期望 0600", perm)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".state.json.tmp-") {
			t.Errorf("残留临时文件: %s", e.Name())
		}
	}
}

func TestLoadCorruptJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(StatePath(dir), []byte("{not json"), 0o600); err != nil {
		t.Fatalf("写入: %v", err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("损坏的 state.json 期望报错，得到 nil")
	}
}

func TestLoadUnsupportedSchema(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(StatePath(dir), []byte(`{"schema": 99}`), 0o600); err != nil {
		t.Fatalf("写入: %v", err)
	}
	_, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), "不受支持") {
		t.Fatalf("期望 schema 不受支持错误，得到 %v", err)
	}
}

func TestLoadMissingFieldDefaultsSchema(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(StatePath(dir), []byte(`{"last_result": "ok"}`), 0o600); err != nil {
		t.Fatalf("写入: %v", err)
	}
	st, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Schema != Schema {
		t.Errorf("缺失 schema 时应补默认 %d，得到 %d", Schema, st.Schema)
	}
}

func TestMarkAttemptSuccessFailure(t *testing.T) {
	st := &State{Schema: Schema}
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	st.MarkAttempt(now)
	if st.LastAttemptAt == "" {
		t.Error("MarkAttempt 应设置 LastAttemptAt")
	}
	st.MarkSuccess(now, ResultOK)
	if st.LastResult != ResultOK {
		t.Errorf("LastResult = %q，期望 ok", st.LastResult)
	}
	st.MarkFailure(ResultInvalid, "校验失败")
	if st.LastResult != ResultInvalid || st.LastError != "校验失败" {
		t.Errorf("MarkFailure 后 state = %+v", st)
	}
	if st.LastSuccessAt == "" {
		t.Error("MarkFailure 不应清空 LastSuccessAt")
	}
}

func TestPaths(t *testing.T) {
	dir := "/var/lib/mirage"
	if got := StatePath(dir); got != filepath.Join(dir, "state.json") {
		t.Errorf("StatePath = %q", got)
	}
	if got := LastGoodPath(dir); got != filepath.Join(dir, "last-good.yaml") {
		t.Errorf("LastGoodPath = %q", got)
	}
	if got := LockPath(dir); got != filepath.Join(dir, "lock") {
		t.Errorf("LockPath = %q", got)
	}
}

func TestAcquireRelease(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	lock, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if _, err := os.Stat(LockPath(dir)); err != nil {
		t.Errorf("锁文件应存在: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	lock2, err := Acquire(dir)
	if err != nil {
		t.Fatalf("释放后重新 Acquire: %v", err)
	}
	_ = lock2.Release()
}

func TestAcquireConflict(t *testing.T) {
	dir := t.TempDir()
	lock, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer func() { _ = lock.Release() }()

	if _, err := Acquire(dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("期望 ErrLocked，得到 %v", err)
	}
}

func TestAcquireCreatesDir0700(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "state")
	lock, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer func() { _ = lock.Release() }()

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("状态目录权限 = %04o，期望 0700", perm)
	}
}
