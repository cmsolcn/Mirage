package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/cmsolcn/mirage/internal/model"
)

// loadPatchesContent 把内容写到临时 patches.yaml 并加载。
func loadPatchesContent(t *testing.T, content string) (*model.Patches, []string, error) {
	t.Helper()
	path := writeInput(t, t.TempDir(), "patches.yaml", content)
	return LoadPatches(path)
}

func TestLoadPatchesDefaults(t *testing.T) {
	content := `version: 1
patches:
  - name: "reality"
    match: {type: vless}
    set:
      udp: true
  - name: "disabled"
    enabled: false
    match: {type: direct}
`
	p, warns, err := loadPatchesContent(t, content)
	if err != nil {
		t.Fatalf("LoadPatches: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("不应有警告，得到 %v", warns)
	}
	if len(p.Patches) != 2 {
		t.Fatalf("规则数 = %d，期望 2", len(p.Patches))
	}
	if !p.Patches[0].IsEnabled() {
		t.Error("未显式 enabled 的规则默认应启用")
	}
	if p.Patches[1].IsEnabled() {
		t.Error("enabled: false 的规则应禁用")
	}
}

func TestLoadPatchesEmptyMatchWarns(t *testing.T) {
	content := `version: 1
patches:
  - name: "all"
    set: {udp: true}
`
	_, warns, err := loadPatchesContent(t, content)
	if err != nil {
		t.Fatalf("LoadPatches: %v", err)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "match 为空") {
		t.Errorf("应有空 match 警告，得到 %v", warns)
	}
}

func TestLoadPatchesMissing(t *testing.T) {
	p, warns, err := LoadPatches(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil || p != nil || warns != nil {
		t.Fatalf("缺失文件应返回 (nil, nil, nil)，得到 (%v, %v, %v)", p, warns, err)
	}
}

func TestLoadPatchesEmptyFile(t *testing.T) {
	p, warns, err := loadPatchesContent(t, "   \n")
	if err != nil {
		t.Fatalf("空 patches 文件应等价于空规则集: %v", err)
	}
	if p == nil || p.Version != 1 || len(p.Patches) != 0 {
		t.Fatalf("得到 %#v", p)
	}
	if len(warns) != 0 {
		t.Errorf("不应有警告，得到 %v", warns)
	}
}

func TestLoadPatchesErrors(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "version 错误",
			content: "version: 2\npatches: []\n",
			want:    "version 必须为 1",
		},
		{
			name:    "非法正则",
			content: "version: 1\npatches:\n  - match: {name: \"[\"}\n",
			want:    "不是合法正则",
		},
		{
			name:    "delete 为空字符串",
			content: "version: 1\npatches:\n  - match: {type: vless}\n    delete: [\"  \"]\n",
			want:    "不能为空",
		},
		{
			name:    "set 路径含空段",
			content: "version: 1\npatches:\n  - match: {type: vless}\n    set:\n      \"reality-opts..x\": true\n",
			want:    "含空段",
		},
		{
			name:    "delete 路径含空段",
			content: "version: 1\npatches:\n  - match: {type: vless}\n    delete: [\"a..b\"]\n",
			want:    "含空段",
		},
		{
			name:    "未知字段",
			content: "version: 1\nextra: 1\n",
			want:    "field",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := loadPatchesContent(t, c.content)
			if err == nil {
				t.Fatalf("期望报错，但通过了")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误信息 = %q，期望包含 %q", err, c.want)
			}
		})
	}
}
