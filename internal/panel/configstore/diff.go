package configstore

import (
	"fmt"
	"strings"
)

// DiffResult 是行级近似 diff 的结果（design §16.5）。
type DiffResult struct {
	// Unified 是 unified 风格的差异文本。
	Unified string `json:"unified"`
	// Added 是新增行数。
	Added int `json:"added"`
	// Removed 是删除行数。
	Removed int `json:"removed"`
}

// Diff 计算两份 YAML 文本的行级近似差异。
//
// 算法：先求公共前缀与公共后缀，中间的不一致区间整体输出为删除块与新增块。
// 对配置编辑场景足够（用户关心"改了哪些行"），且保证确定性、无第三方依赖。
func Diff(oldData, newData []byte) DiffResult {
	oldLines := splitLines(oldData)
	newLines := splitLines(newData)

	prefix := 0
	for prefix < len(oldLines) && prefix < len(newLines) && oldLines[prefix] == newLines[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(oldLines)-prefix && suffix < len(newLines)-prefix &&
		oldLines[len(oldLines)-1-suffix] == newLines[len(newLines)-1-suffix] {
		suffix++
	}

	removed := oldLines[prefix : len(oldLines)-suffix]
	added := newLines[prefix : len(newLines)-suffix]
	if len(removed) == 0 && len(added) == 0 {
		return DiffResult{}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "--- a\n+++ b\n")
	fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", prefix+1, len(removed), prefix+1, len(added))
	for _, line := range removed {
		b.WriteString("-")
		b.WriteString(line)
		b.WriteString("\n")
	}
	for _, line := range added {
		b.WriteString("+")
		b.WriteString(line)
		b.WriteString("\n")
	}
	return DiffResult{Unified: b.String(), Added: len(added), Removed: len(removed)}
}

// splitLines 按行切分；末尾换行不产生空行。
func splitLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	lines := strings.Split(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
