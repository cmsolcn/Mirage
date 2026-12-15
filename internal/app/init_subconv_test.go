package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/config"
)

// TestInitWithNodeURI 验证 mirage init --url 'vless://...' 可直接生成可用配置。
func TestInitWithNodeURI(t *testing.T) {
	dir := initTestDir(t)
	uri := appVlessURI("init-node")
	res, err := Init(InitOptions{Dir: dir, URL: uri})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if res.URL != uri {
		t.Errorf("URL = %q，期望原始节点 URI", res.URL)
	}
	set, warns, err := config.LoadAll(dir)
	if err != nil {
		t.Fatalf("生成的模板无法加载: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("模板产生 warning: %v", warns)
	}
	if set.Sources.Source.URL != uri {
		t.Errorf("sources.url 被改写: %q", set.Sources.Source.URL)
	}
	data, err := os.ReadFile(filepath.Join(dir, "sources.yaml"))
	if err != nil {
		t.Fatalf("读取 sources.yaml: %v", err)
	}
	for _, want := range []string{"# nodes:", "source.nodes", "跳过 HTTP 拉取"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("sources.yaml 模板缺少说明 %q", want)
		}
	}
}

// TestInitNodeURIInvalidRedacted 验证非法节点 URI 的 init 错误不回显凭据且不落盘。
func TestInitNodeURIInvalidRedacted(t *testing.T) {
	dir := initTestDir(t)
	secret := "INIT-SECRET-9f2a"
	uri := "vless://" + secret + "@example.com:443?security=tls#x"
	_, err := Init(InitOptions{Dir: dir, URL: uri})
	if !errors.Is(err, ErrConfig) {
		t.Fatalf("期望 ErrConfig，得到 %v", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("init 错误泄漏凭据: %v", err)
	}
	if !strings.Contains(err.Error(), "uuid 无效") {
		t.Errorf("错误应包含字段名: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "sources.yaml")); !os.IsNotExist(statErr) {
		t.Errorf("校验失败不应写出文件: %v", statErr)
	}
}
