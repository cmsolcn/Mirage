//go:build !xray

package xray

import (
	"errors"
	"testing"
)

func TestNewDefaultBuildNotCompiled(t *testing.T) {
	_, err := New(Options{APIAddr: "127.0.0.1:1"})
	if err == nil {
		t.Fatal("默认构建 New 应返回 ErrNotCompiled")
	}
	if !errors.Is(err, ErrNotCompiled) {
		t.Fatalf("错误应可 errors.Is(ErrNotCompiled): %v", err)
	}
}
