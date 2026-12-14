// Package auth 提供面板的最小安全能力：argon2id 密码、会话、CSRF、TOTP、登录限流。
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// 默认 argon2id 参数（OWASP 建议量级；测试可用 HashPasswordWith 降参）。
const (
	defaultMemory  uint32 = 64 * 1024
	defaultTime    uint32 = 3
	defaultThreads uint8  = 2
	defaultKeyLen  uint32 = 32
	saltLen               = 16
)

// ErrInvalidHash 表示 password_hash 不是合法的 PHC 字符串。
var ErrInvalidHash = errors.New("非法密码哈希（需要 argon2id PHC 字符串）")

// HashPassword 使用默认参数生成 argon2id PHC 字符串。
func HashPassword(password string) (string, error) {
	return HashPasswordWith(password, defaultMemory, defaultTime, defaultThreads)
}

// HashPasswordWith 允许自定义参数（测试用）；参数必须为正。
func HashPasswordWith(password string, memory, iterations uint32, threads uint8) (string, error) {
	if password == "" {
		return "", errors.New("密码不能为空")
	}
	if memory == 0 || iterations == 0 || threads == 0 {
		return "", errors.New("argon2 参数必须为正")
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("生成 salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, iterations, memory, threads, defaultKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, iterations, threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword 校验密码与 PHC 哈希是否匹配（常量时间比较）。
func VerifyPassword(encoded, password string) (bool, error) {
	params, salt, key, err := decodeHash(encoded)
	if err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(password), salt, params.iterations, params.memory, params.threads, uint32(len(key)))
	return subtle.ConstantTimeCompare(got, key) == 1, nil
}

type argonParams struct {
	memory     uint32
	iterations uint32
	threads    uint8
}

func decodeHash(encoded string) (argonParams, []byte, []byte, error) {
	var p argonParams
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return p, nil, nil, ErrInvalidHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return p, nil, nil, ErrInvalidHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.iterations, &p.threads); err != nil {
		return p, nil, nil, ErrInvalidHash
	}
	if p.memory == 0 || p.iterations == 0 || p.threads == 0 {
		return p, nil, nil, ErrInvalidHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return p, nil, nil, ErrInvalidHash
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) == 0 {
		return p, nil, nil, ErrInvalidHash
	}
	return p, salt, key, nil
}
