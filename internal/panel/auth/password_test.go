package auth

import (
	"strings"
	"testing"
)

func TestHashVerifyPassword(t *testing.T) {
	hash, err := HashPasswordWith("s3cret!", 8*1024, 1, 1)
	if err != nil {
		t.Fatalf("HashPasswordWith: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("哈希格式不对: %s", hash)
	}
	ok, err := VerifyPassword(hash, "s3cret!")
	if err != nil || !ok {
		t.Fatalf("正确密码应通过: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword(hash, "wrong")
	if err != nil || ok {
		t.Fatalf("错误密码应失败: ok=%v err=%v", ok, err)
	}
}

func TestHashPasswordRejectsEmpty(t *testing.T) {
	if _, err := HashPassword(""); err == nil {
		t.Fatal("空密码应被拒绝")
	}
	if _, err := HashPasswordWith("x", 0, 1, 1); err == nil {
		t.Fatal("非法参数应被拒绝")
	}
}

func TestVerifyPasswordInvalidHash(t *testing.T) {
	for _, bad := range []string{"", "not-a-hash", "$argon2i$v=19$m=1,t=1,p=1$AA$AA", "$argon2id$v=19$m=0,t=1,p=1$AA$AA"} {
		if _, err := VerifyPassword(bad, "x"); err == nil {
			t.Fatalf("非法哈希应报错: %q", bad)
		}
	}
}

func TestPasswordHashIsRandomized(t *testing.T) {
	a, _ := HashPasswordWith("same", 4*1024, 1, 1)
	b, _ := HashPasswordWith("same", 4*1024, 1, 1)
	if a == b {
		t.Fatal("相同密码两次哈希应因随机 salt 不同")
	}
}
