package app

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/cmsolcn/mirage/internal/config"
)

// initTestDir 返回临时目录下尚未创建的子目录路径。
func initTestDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "mirage")
}

func TestInitGeneratesValidFiles(t *testing.T) {
	dir := initTestDir(t)
	res, err := Init(InitOptions{Dir: dir, URL: "https://panel.example.com:2096/mihomo/FAKE"})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if len(res.Files) != 3 {
		t.Fatalf("Files = %v，期望 3 个文件", res.Files)
	}
	if res.URL != "https://panel.example.com:2096/mihomo/FAKE" {
		t.Errorf("URL = %q", res.URL)
	}

	// 权限：目录 0700、文件 0600。
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("目录权限 = %04o，期望 0700", perm)
	}
	for _, name := range initFileOrder {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", name, err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("%s 权限 = %04o，期望 0600", name, perm)
		}
	}

	// 严格的运行时加载器必须能加载这些模板。
	set, warns, err := config.LoadAll(dir)
	if err != nil {
		t.Fatalf("生成的模板无法通过 config.LoadAll: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("模板产生 warning: %v", warns)
	}
	if set.Sources.Source.URL != res.URL {
		t.Errorf("sources.url = %q，期望 %q", set.Sources.Source.URL, res.URL)
	}

	overlay, err := os.ReadFile(filepath.Join(dir, "overlay.yaml"))
	if err != nil {
		t.Fatalf("读取 overlay: %v", err)
	}
	secretRe := regexp.MustCompile(`secret: "[0-9a-f]{32}"`)
	if !secretRe.Match(overlay) {
		t.Errorf("overlay 缺少 32 位十六进制 secret:\n%s", overlay)
	}
	patches, err := os.ReadFile(filepath.Join(dir, "patches.yaml"))
	if err != nil {
		t.Fatalf("读取 patches: %v", err)
	}
	if !regexp.MustCompile(`(?m)^version: 1`).Match(patches) {
		t.Errorf("patches.yaml 缺少 version: 1")
	}
}

func TestInitFromPanelAndSubID(t *testing.T) {
	dir := initTestDir(t)
	res, err := Init(InitOptions{Dir: dir, PanelURL: "https://panel.example.com:2096/", SubID: "abc-123"})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	want := "https://panel.example.com:2096/mihomo/abc-123"
	if res.URL != want {
		t.Errorf("URL = %q，期望 %q", res.URL, want)
	}
}

func TestInitRefusesExistingWithoutForce(t *testing.T) {
	dir := initTestDir(t)
	opts := InitOptions{Dir: dir, URL: "https://panel.example.com:2096/mihomo/FAKE"}
	if _, err := Init(opts); err != nil {
		t.Fatalf("首次 Init: %v", err)
	}
	if _, err := Init(opts); !errors.Is(err, ErrExists) {
		t.Fatalf("重复 Init 期望 ErrExists，得到 %v", err)
	}

	opts.Force = true
	opts.URL = "https://panel.example.com:2096/mihomo/OTHER"
	if _, err := Init(opts); err != nil {
		t.Fatalf("--force Init: %v", err)
	}
	set, _, err := config.LoadAll(dir)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if set.Sources.Source.URL != opts.URL {
		t.Errorf("force 未覆盖 sources.url: %q", set.Sources.Source.URL)
	}
}

func TestInitSecretIsRandom(t *testing.T) {
	secret := func(dir string) string {
		t.Helper()
		if _, err := Init(InitOptions{Dir: dir, URL: "https://panel.example.com:2096/mihomo/FAKE"}); err != nil {
			t.Fatalf("Init: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "overlay.yaml"))
		if err != nil {
			t.Fatalf("读取 overlay: %v", err)
		}
		m := regexp.MustCompile(`secret: "([0-9a-f]{32})"`).FindSubmatch(data)
		if m == nil {
			t.Fatalf("overlay 中未找到 secret:\n%s", data)
		}
		return string(m[1])
	}
	a := secret(initTestDir(t))
	b := secret(initTestDir(t))
	if a == b {
		t.Errorf("两次 init 生成了相同 secret: %s", a)
	}
}

func TestInitRequiresURL(t *testing.T) {
	if _, err := Init(InitOptions{Dir: initTestDir(t)}); !errors.Is(err, ErrConfig) {
		t.Fatalf("缺少 URL 期望 ErrConfig，得到 %v", err)
	}
}

func TestInitPartialPanelArgs(t *testing.T) {
	if _, err := Init(InitOptions{Dir: initTestDir(t), PanelURL: "https://panel.example.com:2096"}); !errors.Is(err, ErrConfig) {
		t.Fatalf("缺少 sub-id 期望 ErrConfig，得到 %v", err)
	}
}
