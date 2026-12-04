package model

// Patches 是 patches.yaml 的严格解析结果。
type Patches struct {
	Version int         `yaml:"version"`
	Patches []PatchRule `yaml:"patches"`
}

// PatchRule 是一条节点字段补丁规则。
// Match 的字符串值按 Go 正则子串匹配；Set/Delete 的键支持点路径。
type PatchRule struct {
	Name    string         `yaml:"name"`
	Enabled *bool          `yaml:"enabled"`
	Match   map[string]any `yaml:"match"`
	Set     map[string]any `yaml:"set"`
	Delete  []string       `yaml:"delete"`
}

// IsEnabled 返回规则是否启用；缺省（未写 enabled）视为启用。
func (r PatchRule) IsEnabled() bool { return r.Enabled == nil || *r.Enabled }
