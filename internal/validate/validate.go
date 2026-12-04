// Package validate 提供写 live 前的两层校验（design §9）。
//
//   - L1：Mirage 自己的结构检查，快、无外部依赖；
//   - L2：`mihomo -t` 内核校验，权威判定配置能否被 mihomo 接受。
package validate

import (
	"errors"
	"fmt"

	"gopkg.in/yaml.v3"
)

// ErrInvalid 表示候选配置未通过校验（L1 或 mihomo -t），CLI 映射退出码 78。
var ErrInvalid = errors.New("候选配置未通过校验")

// builtinPolicies 是 mihomo 内置策略名，可被 rules 直接引用。
var builtinPolicies = map[string]bool{
	"DIRECT":      true,
	"REJECT":      true,
	"REJECT-DROP": true,
	"PASS":        true,
	"COMPATIBLE":  true,
	"GLOBAL":      true,
}

// L1 对渲染后的候选配置做本地结构检查（design §9.1）。
// 只检查结构与引用完整性，不判断协议字段、端口或凭据是否有效。
func L1(data []byte) error {
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%w: 候选配置不是合法 YAML: %v", ErrInvalid, err)
	}
	if len(doc) == 0 {
		return fmt.Errorf("%w: 候选配置为空", ErrInvalid)
	}

	proxies, err := objectList(doc["proxies"], "proxies")
	if err != nil {
		return err
	}
	if len(proxies) == 0 {
		return fmt.Errorf("%w: proxies 为空", ErrInvalid)
	}
	proxyNames, err := uniqueNames(proxies, "proxies", "节点名")
	if err != nil {
		return err
	}

	groups, err := objectList(doc["proxy-groups"], "proxy-groups")
	if err != nil {
		return err
	}
	groupNames, err := uniqueNames(groups, "proxy-groups", "分组名")
	if err != nil {
		return err
	}

	rules, err := ruleList(doc["rules"])
	if err != nil {
		return err
	}

	policies := make(map[string]bool, len(builtinPolicies)+len(proxyNames)+len(groupNames))
	for name := range builtinPolicies {
		policies[name] = true
	}
	for _, name := range proxyNames {
		policies[name] = true
	}
	for _, name := range groupNames {
		policies[name] = true
	}

	for i, rule := range rules {
		fields, ok := splitRuleFields(rule)
		if !ok || len(fields) < 2 {
			return fmt.Errorf("%w: rules[%d] 格式不合法 %q", ErrInvalid, i, rule)
		}
		policy := fields[len(fields)-1]
		if policy == "" || !policies[policy] {
			return fmt.Errorf("%w: rules[%d] 引用了不存在的策略 %q", ErrInvalid, i, policy)
		}
	}
	return nil
}

// objectList 把 YAML 值规整为映射数组；nil/缺失视为空数组。
func objectList(v any, field string) ([]map[string]any, error) {
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: %s 必须是数组", ErrInvalid, field)
	}
	out := make([]map[string]any, 0, len(list))
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: %s[%d] 必须是映射", ErrInvalid, field, i)
		}
		out = append(out, m)
	}
	return out, nil
}

// uniqueNames 校验元素含非空且唯一的 name 字段。
func uniqueNames(items []map[string]any, field, kind string) ([]string, error) {
	names := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for i, item := range items {
		name, _ := item["name"].(string)
		if name == "" {
			return nil, fmt.Errorf("%w: %s[%d] 缺少非空 name", ErrInvalid, field, i)
		}
		if seen[name] {
			return nil, fmt.Errorf("%w: %s 中%s重复 %q", ErrInvalid, field, kind, name)
		}
		seen[name] = true
		names = append(names, name)
	}
	return names, nil
}

// ruleList 把 YAML 值规整为字符串数组；nil/缺失视为空数组。
func ruleList(v any) ([]string, error) {
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: rules 必须是字符串数组", ErrInvalid)
	}
	out := make([]string, 0, len(list))
	for i, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%w: rules[%d] 必须是字符串", ErrInvalid, i)
		}
		out = append(out, s)
	}
	return out, nil
}

// splitRuleFields 按顶层逗号切分规则（忽略括号内的逗号，支持逻辑规则）。
func splitRuleFields(rule string) ([]string, bool) {
	var fields []string
	var cur []byte
	depth := 0
	for i := 0; i < len(rule); i++ {
		switch c := rule[i]; c {
		case '(':
			depth++
			cur = append(cur, c)
		case ')':
			if depth == 0 {
				return nil, false
			}
			depth--
			cur = append(cur, c)
		case ',':
			if depth == 0 {
				fields = append(fields, string(cur))
				cur = nil
				continue
			}
			cur = append(cur, c)
		default:
			cur = append(cur, c)
		}
	}
	if depth != 0 {
		return nil, false
	}
	fields = append(fields, string(cur))
	for i := range fields {
		fields[i] = trimSpace(fields[i])
	}
	if len(fields) < 2 {
		return nil, false
	}
	return fields, true
}

// trimSpace 去掉规则字段两端的 ASCII 空白。
func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && isSpace(s[start]) {
		start++
	}
	for end > start && isSpace(s[end-1]) {
		end--
	}
	return s[start:end]
}

// isSpace 判断 ASCII 空白字符。
func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}
