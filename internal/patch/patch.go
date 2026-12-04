// Package patch 对合并后的 proxies 应用节点字段补丁（design §6.4、§6.6）。
//
// 语义：
//   - 按 patches 数组顺序依次应用，后应用者覆盖先应用者；
//   - match 各键为 AND；字符串值为 Go 正则子串匹配，布尔/数字精确比较，缺失字段视为不匹配；
//     空 match 匹配全部节点（加载期已给出警告）；
//   - set 键支持点路径，中间层缺失时创建 map；
//   - delete 支持点路径，删除不存在字段为 no-op；
//   - 补丁只作用于 proxies，不作用于分组/规则。
//
// 本包为纯函数包：不做网络、文件与进程 I/O。加载期（internal/config）负责正则编译与
// 路径合法性检查；本包对运行时结构冲突返回 ErrConflict（CLI 映射退出码 78）。
package patch

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/cmsolcn/mirage/internal/model"
)

// ErrConflict 表示补丁运行时无法应用（例如点路径中间层已存在非 map 值），CLI 映射退出码 78。
var ErrConflict = errors.New("补丁运行时冲突")

// compiledRule 是编译后的补丁规则：字符串匹配值预先编译为正则。
type compiledRule struct {
	label   string
	rule    model.PatchRule
	regexps map[string]*regexp.Regexp // match 键 → 编译后的正则
}

// Apply 对 proxies 原地应用补丁，返回同一数组（便于链式调用）。
// patches 为 nil 或没有启用的规则时原样返回。
func Apply(proxies []any, patches *model.Patches) ([]any, error) {
	if patches == nil || len(patches.Patches) == 0 {
		return proxies, nil
	}

	rules := make([]compiledRule, 0, len(patches.Patches))
	for i := range patches.Patches {
		rule := patches.Patches[i]
		if !rule.IsEnabled() {
			continue
		}
		cr := compiledRule{
			label:   ruleLabel(i, rule),
			rule:    rule,
			regexps: make(map[string]*regexp.Regexp, len(rule.Match)),
		}
		for key, val := range rule.Match {
			pattern, ok := val.(string)
			if !ok {
				continue // 非字符串按精确比较处理
			}
			re, err := regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("%w: 补丁 %s 的 match.%s: %v", ErrConflict, cr.label, key, err)
			}
			cr.regexps[key] = re
		}
		rules = append(rules, cr)
	}
	if len(rules) == 0 {
		return proxies, nil
	}

	for i, item := range proxies {
		proxy, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: proxies[%d] 不是映射，无法应用补丁", ErrConflict, i)
		}
		for _, cr := range rules {
			matched, err := cr.matches(proxy)
			if err != nil {
				return nil, err
			}
			if !matched {
				continue
			}
			if err := applySet(proxy, cr.rule.Set, cr.label); err != nil {
				return nil, err
			}
			if err := applyDelete(proxy, cr.rule.Delete, cr.label); err != nil {
				return nil, err
			}
		}
	}
	return proxies, nil
}

// matches 判断节点是否满足规则的全部 match 键（AND 语义）。
func (cr compiledRule) matches(proxy map[string]any) (bool, error) {
	for key, expected := range cr.rule.Match {
		actual, ok := getPath(proxy, key)
		if !ok {
			return false, nil
		}
		if re, isRegex := cr.regexps[key]; isRegex {
			s, ok := actual.(string)
			if !ok {
				return false, nil
			}
			if !re.MatchString(s) {
				return false, nil
			}
			continue
		}
		if !equalValue(actual, expected) {
			return false, nil
		}
	}
	return true, nil
}

// equalValue 比较 match 的非正则值：布尔/数字精确相等，其他做深比较。
func equalValue(actual, expected any) bool {
	if expected == nil {
		return actual == nil
	}
	switch e := expected.(type) {
	case bool:
		a, ok := actual.(bool)
		return ok && a == e
	case int:
		return numberEqual(actual, float64(e))
	case int64:
		return numberEqual(actual, float64(e))
	case float64:
		return numberEqual(actual, e)
	case string:
		a, ok := actual.(string)
		return ok && a == e
	default:
		return reflect.DeepEqual(actual, expected)
	}
}

// numberEqual 把 YAML 数字统一成 float64 比较。
func numberEqual(actual any, expected float64) bool {
	switch a := actual.(type) {
	case int:
		return float64(a) == expected
	case int64:
		return float64(a) == expected
	case uint64:
		return float64(a) == expected
	case float64:
		return a == expected
	default:
		return false
	}
}

// applySet 按点路径写入字段；键排序保证多次应用顺序确定（D11）。
func applySet(proxy map[string]any, set map[string]any, label string) error {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if err := setPath(proxy, key, set[key], label); err != nil {
			return err
		}
	}
	return nil
}

// applyDelete 按点路径删除字段；不存在的路径为 no-op。
func applyDelete(proxy map[string]any, paths []string, label string) error {
	for _, path := range paths {
		if err := deletePath(proxy, path, label); err != nil {
			return err
		}
	}
	return nil
}

// setPath 写入嵌套字段，必要时创建中间 map。
func setPath(root map[string]any, path string, value any, label string) error {
	parts, err := splitPath(path, label, "set")
	if err != nil {
		return err
	}
	cur := root
	for i := 0; i < len(parts)-1; i++ {
		next, exists := cur[parts[i]]
		if !exists {
			created := make(map[string]any)
			cur[parts[i]] = created
			cur = created
			continue
		}
		m, ok := next.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: 补丁 %s 的 set.%s：中间层 %q 不是映射",
				ErrConflict, label, path, strings.Join(parts[:i+1], "."))
		}
		cur = m
	}
	cur[parts[len(parts)-1]] = value
	return nil
}

// deletePath 删除嵌套字段；路径不存在时静默返回（no-op）。
func deletePath(root map[string]any, path string, label string) error {
	parts, err := splitPath(path, label, "delete")
	if err != nil {
		return err
	}
	cur := root
	for _, part := range parts[:len(parts)-1] {
		next, ok := cur[part].(map[string]any)
		if !ok {
			return nil
		}
		cur = next
	}
	delete(cur, parts[len(parts)-1])
	return nil
}

// getPath 读取点路径字段。
func getPath(root map[string]any, path string) (any, bool) {
	parts := strings.Split(path, ".")
	cur := any(root)
	for _, part := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// splitPath 校验并切分点路径（加载期已校验，此处为防御性检查）。
func splitPath(path, label, field string) ([]string, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("%w: 补丁 %s 的 %s 路径不能为空", ErrConflict, label, field)
	}
	parts := strings.Split(path, ".")
	for _, part := range parts {
		if strings.TrimSpace(part) == "" {
			return nil, fmt.Errorf("%w: 补丁 %s 的 %s 路径 %q 含空段", ErrConflict, label, field, path)
		}
	}
	return parts, nil
}

// ruleLabel 生成用于错误/日志的规则标识（与 internal/config 的规则标签保持一致）。
func ruleLabel(index int, rule model.PatchRule) string {
	if rule.Name != "" {
		return fmt.Sprintf("#%d(%s)", index+1, rule.Name)
	}
	return fmt.Sprintf("#%d", index+1)
}
