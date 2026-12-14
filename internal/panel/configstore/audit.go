package configstore

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// AuditEntry 是配置下发审计的一条记录（design §16.5）。
type AuditEntry struct {
	Time         string `json:"time"`
	Actor        string `json:"actor"`
	Action       string `json:"action"`
	Result       string `json:"result"`
	SHA256Before string `json:"sha256_before,omitempty"`
	SHA256After  string `json:"sha256_after,omitempty"`
	DiffHash     string `json:"diff_hash,omitempty"`
	Message      string `json:"message,omitempty"`
}

// AppendAudit 追加一条审计记录到 JSONL 文件（0600，目录 0700）。
func AppendAudit(path string, entry AuditEntry) error {
	if entry.Time == "" {
		entry.Time = time.Now().Format(time.RFC3339Nano)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("创建审计目录: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("打开审计文件: %w", err)
	}
	defer f.Close()
	if err := f.Chmod(0o600); err != nil {
		return fmt.Errorf("设置审计文件权限: %w", err)
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("序列化审计记录: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("写入审计记录: %w", err)
	}
	return nil
}

// ReadAudit 读取审计文件最近 limit 条记录（文件不存在时返回空）。
func ReadAudit(path string, limit int) ([]AuditEntry, error) {
	if limit <= 0 {
		limit = 20
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("打开审计文件: %w", err)
	}
	defer f.Close()

	var all []AuditEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var entry AuditEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue // 跳过损坏行，审计读取尽力而为
		}
		all = append(all, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取审计文件: %w", err)
	}
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all, nil
}
