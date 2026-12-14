package configstore

import "testing"

func TestDiff(t *testing.T) {
	cases := []struct {
		name             string
		oldData, newData string
		added, removed   int
		contains         []string
		empty            bool
	}{
		{"相同", "a\nb\n", "a\nb\n", 0, 0, nil, true},
		{"修改一行", "a\nb\nc\n", "a\nx\nc\n", 1, 1, []string{"-b", "+x", "@@ -2,1 +2,1 @@"}, false},
		{"新增行", "a\nb\n", "a\nb\nc\n", 1, 0, []string{"+c"}, false},
		{"删除行", "a\nb\nc\n", "a\nc\n", 0, 1, []string{"-b"}, false},
		{"空旧内容", "", "a\n", 1, 0, []string{"+a"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Diff([]byte(tc.oldData), []byte(tc.newData))
			if got.Added != tc.added || got.Removed != tc.removed {
				t.Fatalf("added/removed = %d/%d, want %d/%d", got.Added, got.Removed, tc.added, tc.removed)
			}
			if tc.empty && got.Unified != "" {
				t.Fatalf("期望空 diff，得到 %q", got.Unified)
			}
			for _, want := range tc.contains {
				if !containsString(got.Unified, want) {
					t.Fatalf("unified 缺少 %q:\n%s", want, got.Unified)
				}
			}
			// 确定性：两次结果一致。
			again := Diff([]byte(tc.oldData), []byte(tc.newData))
			if again != got {
				t.Fatalf("两次 Diff 不一致")
			}
		})
	}
}

func containsString(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || (len(sub) > 0 && (stringsIndex(s, sub) >= 0)))
}

func stringsIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
