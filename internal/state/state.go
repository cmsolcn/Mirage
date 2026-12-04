// Package state 管理 /var/lib/mirage 下的 state.json 与文件锁。
//
// 设计依据：docs/design.md §10.1（state.json schema，不含密钥）、§7.1 步骤 0（flock 排它锁）。
// state.json 使用原子写：同目录临时文件 → fsync → rename → fsync 目录。
package state

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Schema 是当前 state.json 的 schema 版本。
const Schema = 1

// last_result 的取值（design §10.1，另有扩展值 allowed）。
const (
	ResultOK                = "ok"
	ResultNoOp              = "no-op"
	ResultNoReload          = "no-reload"
	ResultInvalid           = "invalid"
	ResultSourceUnavailable = "source-unavailable"
	ResultRolledBack        = "rolled-back"
	ResultIOError           = "io-error"
	ResultEnvError          = "env-error"
	ResultConfigError       = "config-error"
	ResultError             = "error"
)

// ErrLocked 表示另一个 mirage sync 持有状态目录的文件锁。
var ErrLocked = errors.New("另一个 mirage sync 正在运行（文件锁被占用）")

// SourceInfo 记录订阅拉取的元数据（不含 URL/凭据）。
type SourceInfo struct {
	HTTPStatus                 int    `json:"http_status,omitempty"`
	ProfileUpdateIntervalHours int    `json:"profile_update_interval_hours,omitempty"`
	SubscriptionUserinfoRaw    string `json:"subscription_userinfo_raw,omitempty"`
	ProxyCount                 int    `json:"proxy_count,omitempty"`
}

// ControllerInfo 记录 controller 地址与内核版本（不含 secret）。
type ControllerInfo struct {
	Address string `json:"address,omitempty"`
	Version string `json:"version,omitempty"`
}

// MihomoInfo 记录内核校验环境信息。
type MihomoInfo struct {
	Binary     string `json:"binary,omitempty"`
	ValidateOK bool   `json:"validate_ok"`
}

// State 对应 design §10.1 的 state.json。
type State struct {
	Schema           int            `json:"schema"`
	LastAttemptAt    string         `json:"last_attempt_at,omitempty"`
	LastSuccessAt    string         `json:"last_success_at,omitempty"`
	LastResult       string         `json:"last_result,omitempty"`
	LastError        string         `json:"last_error,omitempty"`
	LastConfigSHA256 string         `json:"last_config_sha256,omitempty"`
	LastGoodSHA256   string         `json:"last_good_sha256,omitempty"`
	ReloadPending    bool           `json:"reload_pending"`
	Source           SourceInfo     `json:"source,omitempty"`
	Controller       ControllerInfo `json:"controller,omitempty"`
	Mihomo           MihomoInfo     `json:"mihomo,omitempty"`
}

// StatePath 返回 state.json 路径。
func StatePath(dir string) string { return filepath.Join(dir, "state.json") }

// LastGoodPath 返回 last-good.yaml 路径。
func LastGoodPath(dir string) string { return filepath.Join(dir, "last-good.yaml") }

// LockPath 返回锁文件路径。
func LockPath(dir string) string { return filepath.Join(dir, "lock") }

// Load 读取 state.json；不存在时返回 schema 正确的空状态。
func Load(dir string) (*State, error) {
	data, err := os.ReadFile(StatePath(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return &State{Schema: Schema}, nil
	}
	if err != nil {
		return nil, err
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	if st.Schema == 0 {
		st.Schema = Schema
	}
	if st.Schema != Schema {
		return nil, errors.New("state.json 的 schema 不受支持（当前 " + strconv.Itoa(st.Schema) + "，支持 " + strconv.Itoa(Schema) + "），请检查或删除该文件")
	}
	return &st, nil
}

// Save 原子写入 state.json（0600）。
func (s *State) Save(dir string) error {
	if s.Schema == 0 {
		s.Schema = Schema
	}
	return writeAtomic(StatePath(dir), s.bytes(), 0o600)
}

// bytes 编码为缩进 JSON（供 Save 与测试使用）。
func (s *State) bytes() []byte {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return []byte("{}")
	}
	return append(data, '\n')
}

// MarkAttempt 记录本次同步尝试时间。
func (s *State) MarkAttempt(now time.Time) {
	s.LastAttemptAt = now.Format(time.RFC3339)
}

// MarkSuccess 记录成功时间与结果。
func (s *State) MarkSuccess(now time.Time, result string) {
	s.LastResult = result
	s.LastError = ""
	s.LastSuccessAt = now.Format(time.RFC3339)
}

// MarkFailure 记录失败结果与已脱敏的错误摘要。
func (s *State) MarkFailure(result, errMsg string) {
	s.LastResult = result
	s.LastError = errMsg
}

// Lock 是状态目录的排它 flock。
type Lock struct {
	f *os.File
}

// Acquire 以非阻塞方式获取状态目录的排它锁；目录不存在时以 0700 创建。
func Acquire(dir string) (*Lock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(LockPath(dir), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, err
	}
	return &Lock{f: f}, nil
}

// Release 释放锁并关闭锁文件。
func (l *Lock) Release() error {
	if l == nil || l.f == nil {
		return nil
	}
	defer l.f.Close()
	return syscall.Flock(int(l.f.Fd()), syscall.LOCK_UN)
}

// writeAtomic 同目录临时文件 → fsync → rename → 目录 fsync。
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
