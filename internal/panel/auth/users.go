package auth

import (
	"encoding/base32"
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// User 是面板登录用户；密码只存 argon2id PHC 哈希。
type User struct {
	Username     string `yaml:"username"`
	PasswordHash string `yaml:"password_hash"`
	TOTPSecret   string `yaml:"totp_secret,omitempty"`
}

// UserFile 是 auth.file 的 schema。
type UserFile struct {
	Users []User `yaml:"users"`
}

// LoadUsers 读取并校验用户文件；文件必须是 0600（防止哈希被其他用户读取）。
func LoadUsers(path string) ([]User, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("读取用户文件: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("用户文件 %s 权限过宽（当前 %o，要求 0600）", path, info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取用户文件: %w", err)
	}
	var file UserFile
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("解析用户文件: %w", err)
	}
	if len(file.Users) == 0 {
		return nil, errors.New("用户文件必须至少包含一个用户")
	}
	seen := make(map[string]struct{}, len(file.Users))
	for i := range file.Users {
		u := &file.Users[i]
		if u.Username == "" {
			return nil, fmt.Errorf("用户 #%d 缺少 username", i+1)
		}
		if _, ok := seen[u.Username]; ok {
			return nil, fmt.Errorf("用户名重复: %s", u.Username)
		}
		seen[u.Username] = struct{}{}
		if _, _, _, err := decodeHash(u.PasswordHash); err != nil {
			return nil, fmt.Errorf("用户 %s: %w", u.Username, err)
		}
		if u.TOTPSecret != "" {
			if _, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(u.TOTPSecret)); err != nil {
				return nil, fmt.Errorf("用户 %s 的 totp_secret 非法: %w", u.Username, err)
			}
		}
	}
	return file.Users, nil
}
