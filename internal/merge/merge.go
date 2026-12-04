// Package merge 把订阅 base 配置与 overlay 覆盖层合并为最终候选配置。
//
// 语义遵循 docs/design.md：
//   - D8/§6.5：map 递归深合并、数组整体替换、prepend-/append- 指令、overlay 禁止直接写 proxies；
//   - §6.7：分组 proxies 的空数组与 "*"/"$ALL" 占位展开为节点名单、默认分组与默认规则、悬空引用检查；
//   - D9：无分组时生成 PROXY/自动，无规则时生成 MATCH,PROXY；
//   - D11/§6.8：用 yaml.v3 确定性渲染（2 空格缩进、稳定键序、末尾换行、无锚点别名）。
//
// 本包为纯函数包：不做网络、文件与进程 I/O。
package merge

import (
	"bytes"
	"errors"
	"fmt"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/model"
)

// ErrUpstream 表示上游订阅内容不合法（非 YAML/空内容/结构异常），CLI 映射退出码 69。
var ErrUpstream = errors.New("上游配置不可用")

// ErrSemantic 表示合并后的配置存在语义错误（重名节点、悬空引用等），CLI 映射退出码 78。
var ErrSemantic = errors.New("配置语义错误")

// 默认分组参数（design D9）。
const (
	defaultProxyGroupName = "PROXY"
	defaultAutoGroupName  = "自动"
	defaultProbeURL       = "http://www.gstatic.com/generate_204"
	defaultProbeInterval  = 300
	defaultProbeTolerance = 50
)

// builtinPolicies 是 mihomo 内置策略名，可被 rules 直接引用。
var builtinPolicies = map[string]bool{
	"DIRECT":      true,
	"REJECT":      true,
	"REJECT-DROP": true,
	"PASS":        true,
	"COMPATIBLE":  true,
	"GLOBAL":      true,
}

// Document 是解析后的 Mihomo 配置树。
type Document map[string]any

// Parse 把 base YAML 解析为 Document，并做深拷贝归一化（避免锚点别名被渲染出来）。
func Parse(data []byte) (Document, error) {
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%w: 订阅不是合法 YAML: %v", ErrUpstream, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: 订阅内容为空", ErrUpstream)
	}
	return Document(normalizeMap(raw)), nil
}

// Merge 把 overlay 合并进 base，并完成指令、占位、默认分组/规则与悬空引用检查。
// 返回的 warnings 是需要提示用户的非致命问题（例如生成了默认分组）。
func Merge(base Document, overlay *model.Overlay) (Document, []string, error) {
	var warns []string

	final := normalizeMap(base)
	if overlay != nil {
		final = mergeMaps(final, normalizeMap(overlay.Raw))
	}

	proxies, err := ensureEntryList(final["proxies"], "proxies")
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	rules, err := ensureRuleList(final["rules"])
	if err != nil {
		return nil, nil, err
	}
	groups, err := ensureEntryList(final["proxy-groups"], "proxy-groups")
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}

	// 指令（overlay 加载期已保证元素类型；这里仍做防御性校验）。
	if overlay != nil {
		if proxies, err = spliceEntries("prepend-proxies", overlay.PrependProxies, proxies, overlay.AppendProxies); err != nil {
			return nil, nil, err
		}
		if rules, err = spliceRules(overlay.PrependRules, rules, overlay.AppendRules); err != nil {
			return nil, nil, err
		}
		if groups, err = spliceEntries("prepend-proxy-groups", overlay.PrependProxyGroups, groups, overlay.AppendProxyGroups); err != nil {
			return nil, nil, err
		}
	}

	final["proxies"] = proxies
	final["rules"] = rules
	final["proxy-groups"] = groups

	names, err := proxyNames(proxies)
	if err != nil {
		return nil, nil, err
	}

	if groups, generated, err := fillGroups(groups, names); err != nil {
		return nil, nil, err
	} else {
		final["proxy-groups"] = groups
		if generated {
			warns = append(warns, "未配置 proxy-groups，已按 D9 生成默认分组 PROXY/自动")
		}
	}

	if rules, generated, err := fillRules(rules); err != nil {
		return nil, nil, err
	} else {
		final["rules"] = rules
		if generated {
			warns = append(warns, "未配置 rules，已生成默认规则 MATCH,PROXY")
		}
	}

	if err := checkRulePolicies(final); err != nil {
		return nil, nil, err
	}
	return final, warns, nil
}

// Render 把最终配置渲染为确定性 YAML（2 空格缩进、末尾换行）。
func Render(doc Document) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("渲染候选配置: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("渲染候选配置: %w", err)
	}
	out := buf.Bytes()
	if !bytes.HasSuffix(out, []byte("\n")) {
		out = append(out, '\n')
	}
	return out, nil
}

// mergeMaps 递归深合并：双方都是 map 时递归，否则 overlay 覆盖（design §6.5）。
func mergeMaps(base, over map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, ov := range over {
		if existing, ok := out[k]; ok {
			bm, bok := existing.(map[string]any)
			om, ook := ov.(map[string]any)
			if bok && ook {
				out[k] = mergeMaps(bm, om)
				continue
			}
		}
		out[k] = ov
	}
	return out
}

// spliceEntries 把 prepend/append 指令拼接进主数组，并校验元素为映射。
func spliceEntries(field string, prependList []any, main []any, appendList []any) ([]any, error) {
	out := make([]any, 0, len(prependList)+len(main)+len(appendList))
	for i, item := range prependList {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: %s[%d] 必须是映射", ErrSemantic, field, i)
		}
		out = append(out, m)
	}
	out = append(out, main...)
	for i, item := range appendList {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: %s[%d] 必须是映射", ErrSemantic, field, i)
		}
		out = append(out, m)
	}
	return out, nil
}

// spliceRules 拼接规则指令，并校验元素为字符串。
func spliceRules(prependList []string, main []string, appendList []string) ([]string, error) {
	out := make([]string, 0, len(prependList)+len(main)+len(appendList))
	out = append(out, prependList...)
	out = append(out, main...)
	out = append(out, appendList...)
	return out, nil
}

// ensureEntryList 把 YAML 值规整为嵌套映射数组；nil/缺失视为空数组。
func ensureEntryList(v any, field string) ([]any, error) {
	if v == nil {
		return []any{}, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s 必须是数组", field)
	}
	out := make([]any, 0, len(list))
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s[%d] 必须是映射", field, i)
		}
		out = append(out, m)
	}
	return out, nil
}

// ensureRuleList 把 YAML 值规整为字符串数组；nil/缺失视为空数组。
func ensureRuleList(v any) ([]string, error) {
	if v == nil {
		return []string{}, nil
	}
	if list, ok := v.([]string); ok {
		return list, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: rules 必须是字符串数组", ErrSemantic)
	}
	out := make([]string, 0, len(list))
	for i, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%w: rules[%d] 必须是字符串", ErrSemantic, i)
		}
		out = append(out, s)
	}
	return out, nil
}

// proxyNames 提取节点名：保序、去重检查、空名报错（design §6.7）。
func proxyNames(proxies []any) ([]string, error) {
	names := make([]string, 0, len(proxies))
	seen := make(map[string]bool, len(proxies))
	for i, item := range proxies {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: proxies[%d] 必须是映射", ErrUpstream, i)
		}
		name, _ := m["name"].(string)
		if name == "" {
			return nil, fmt.Errorf("%w: proxies[%d] 缺少非空 name", ErrUpstream, i)
		}
		if seen[name] {
			return nil, fmt.Errorf("%w: 节点名重复 %q（overlay 与订阅节点冲突时请用 prepend/append-proxies 显式覆盖）", ErrSemantic, name)
		}
		seen[name] = true
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%w: proxies 最终为空", ErrUpstream)
	}
	return names, nil
}

// fillGroups 填充分组占位（空数组、*、$ALL）并生成默认分组（design D9/§6.7）。
func fillGroups(groups []any, names []string) ([]any, bool, error) {
	if len(groups) == 0 {
		return defaultGroups(names), true, nil
	}

	out := make([]any, 0, len(groups))
	seen := make(map[string]bool, len(groups))
	for i, item := range groups {
		g, ok := item.(map[string]any)
		if !ok {
			return nil, false, fmt.Errorf("%w: proxy-groups[%d] 必须是映射", ErrSemantic, i)
		}
		name, _ := g["name"].(string)
		if name == "" {
			return nil, false, fmt.Errorf("%w: proxy-groups[%d] 缺少非空 name", ErrSemantic, i)
		}
		if seen[name] {
			return nil, false, fmt.Errorf("%w: 分组名重复 %q", ErrSemantic, name)
		}
		seen[name] = true

		if v, exists := g["proxies"]; exists {
			filled, err := fillGroupProxies(name, v, names)
			if err != nil {
				return nil, false, err
			}
			g["proxies"] = filled
		}
		out = append(out, g)
	}
	return out, false, nil
}

// fillGroupProxies 展开单个分组的 proxies 占位。
func fillGroupProxies(groupName string, v any, names []string) ([]any, error) {
	if v == nil {
		return toAnyStrings(names), nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: proxy-groups %q 的 proxies 必须是数组", ErrSemantic, groupName)
	}
	if len(list) == 0 {
		return toAnyStrings(names), nil
	}
	out := make([]any, 0, len(list)+len(names))
	for i, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%w: proxy-groups %q 的 proxies[%d] 必须是字符串", ErrSemantic, groupName, i)
		}
		if s == "*" || s == "$ALL" {
			out = append(out, toAnyStrings(names)...)
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

// defaultGroups 按 D9 生成 PROXY（select）与 自动（url-test）。
func defaultGroups(names []string) []any {
	autoProxies := toAnyStrings(names)
	proxyProxies := make([]any, 0, len(names)+2)
	proxyProxies = append(proxyProxies, defaultAutoGroupName, "DIRECT")
	proxyProxies = append(proxyProxies, autoProxies...)

	return []any{
		map[string]any{
			"name":    defaultProxyGroupName,
			"type":    "select",
			"proxies": proxyProxies,
		},
		map[string]any{
			"name":      defaultAutoGroupName,
			"type":      "url-test",
			"url":       defaultProbeURL,
			"interval":  defaultProbeInterval,
			"tolerance": defaultProbeTolerance,
			"proxies":   autoProxies,
		},
	}
}

// fillRules 无规则时生成 MATCH,PROXY（design D9）。
func fillRules(rules []string) ([]string, bool, error) {
	if len(rules) == 0 {
		return []string{"MATCH," + defaultProxyGroupName}, true, nil
	}
	return rules, false, nil
}

// checkRulePolicies 校验 rules 引用的策略/分组/节点存在（design §6.7、§9.1）。
func checkRulePolicies(doc Document) error {
	groups, err := ensureEntryList(doc["proxy-groups"], "proxy-groups")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSemantic, err)
	}
	proxies, err := ensureEntryList(doc["proxies"], "proxies")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	rules, err := ensureRuleList(doc["rules"])
	if err != nil {
		return err
	}

	policies := make(map[string]bool, len(groups)+len(proxies)+len(builtinPolicies))
	for name := range builtinPolicies {
		policies[name] = true
	}
	for _, item := range groups {
		if name, _ := item.(map[string]any)["name"].(string); name != "" {
			policies[name] = true
		}
	}
	for _, item := range proxies {
		if name, _ := item.(map[string]any)["name"].(string); name != "" {
			policies[name] = true
		}
	}

	for i, rule := range rules {
		fields, ok := splitRuleFields(rule)
		if !ok || len(fields) < 2 {
			return fmt.Errorf("%w: rules[%d] 格式不合法 %q（应为 TYPE,PAYLOAD,POLICY 或 MATCH,POLICY）", ErrSemantic, i, rule)
		}
		policy := fields[len(fields)-1]
		if policy == "" {
			return fmt.Errorf("%w: rules[%d] 缺少策略名: %q", ErrSemantic, i, rule)
		}
		if !policies[policy] {
			return fmt.Errorf("%w: rules[%d] 引用了不存在的分组/策略 %q（请检查 proxy-groups 定义）", ErrSemantic, i, policy)
		}
	}
	return nil
}

// splitRuleFields 按顶层逗号切分规则（忽略括号内的逗号，支持逻辑规则）。
func splitRuleFields(rule string) ([]string, bool) {
	var fields []string
	var cur bytes.Buffer
	depth := 0
	for _, r := range rule {
		switch r {
		case '(':
			depth++
			cur.WriteRune(r)
		case ')':
			if depth == 0 {
				return nil, false
			}
			depth--
			cur.WriteRune(r)
		case ',':
			if depth == 0 {
				fields = append(fields, cur.String())
				cur.Reset()
				continue
			}
			cur.WriteRune(r)
		default:
			cur.WriteRune(r)
		}
	}
	if depth != 0 {
		return nil, false
	}
	fields = append(fields, cur.String())
	for i := range fields {
		fields[i] = trimSpace(fields[i])
	}
	if len(fields) < 2 {
		return nil, false
	}
	return fields, true
}

// trimSpace 是不引入 strings 的轻量去空白（规则字段只含 ASCII 空白）。
func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\r' || s[start] == '\n') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r' || s[end-1] == '\n') {
		end--
	}
	return s[start:end]
}

// normalizeMap 深拷贝配置树，断开 YAML 锚点产生的共享引用。
func normalizeMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = normalizeValue(v)
	}
	return out
}

// normalizeValue 深拷贝任意配置值。
func normalizeValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return normalizeMap(t)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = normalizeValue(item)
		}
		return out
	default:
		return v
	}
}

// toAnyStrings 把 []string 转为 []any（YAML 渲染用）。
func toAnyStrings(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

// sortedKeys 便于测试/调试的稳定键序输出。
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
