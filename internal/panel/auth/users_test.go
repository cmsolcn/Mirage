package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeUserFile(t *testing.T, content string, perm os.FileMode) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "panel-users.yaml")
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("写用户文件: %v", err)
	}
	return path
}

func validHash(t *testing.T) string {
	t.Helper()
	hash, err := HashPasswordWith("password", 8*1024, 1, 1)
	if err != nil {
		t.Fatalf("生成哈希: %v", err)
	}
	return hash
}

func TestLoadUsers(t *testing.T) {
	content := "users:\n  - username: admin\n    password_hash: " + validHash(t) + "\n"
	users, err := LoadUsers(writeUserFile(t, content, 0o600))
	if err != nil {
		t.Fatalf("LoadUsers: %v", err)
	}
	if len(users) != 1 || users[0].Username != "admin" {
		t.Fatalf("解析结果不对: %+v", users)
	}
}

func TestLoadUsersRequires0600(t *testing.T) {
	content := "users:\n  - username: admin\n    password_hash: " + validHash(t) + "\n"
	path := writeUserFile(t, content, 0o644)
	if _, err := LoadUsers(path); err == nil || !strings.Contains(err.Error(), "权限") {
		t.Fatalf("宽权限应报错, got %v", err)
	}
}

func TestLoadUsersValidation(t *testing.T) {
	cases := map[string]string{
		"空用户列表":  "users: []\n",
		"重复用户名":  "users:\n  - username: a\n    password_hash: " + validHash(t) + "\n  - username: a\n    password_hash: " + validHash(t) + "\n",
		"缺少用户名":  "users:\n  - password_hash: " + validHash(t) + "\n",
		"非法哈希":   "users:\n  - username: a\n    password_hash: \"bad\"\n",
		"非法totp": "users:\n  - username: a\n    password_hash: " + validHash(t) + "\n    totp_secret: \"!!!\"\n",
		"未知字段":   "users:\n  - username: a\n    password_hash: " + validHash(t) + "\n    extra: 1\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadUsers(writeUserFile(t, content, 0o600)); err == nil {
				t.Fatalf("%s: 期望错误", name)
			}
		})
	}
}

func TestLoadUsersMissingFile(t *testing.T) {
	if _, err := LoadUsers(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Fatal("文件不存在应报错")
	}
}
