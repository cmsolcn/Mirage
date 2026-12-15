package profiles

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/cmsolcn/mirage/internal/subconv"
)

// normalizeContent 把任意可接受的内容规范化为 Clash YAML：
//   - Clash YAML（含 proxies 映射）保持原始字节；
//   - base64 URI 列表 / 明文 URI 列表 / 单个 URI 转换为含 proxies、默认分组与规则的 Clash YAML。
//
// 错误统一包装为 ErrInvalid；subconv 的错误只含行号/协议/字段名，不回显 URI/凭据。
func normalizeContent(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: 内容为空", ErrInvalid)
	}
	if len(data) > MaxContentBytes {
		return nil, fmt.Errorf("%w: 内容超过 %d 字节", ErrInvalid, MaxContentBytes)
	}
	res, err := subconv.Normalize(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if len(res.Content) > MaxContentBytes {
		return nil, fmt.Errorf("%w: 规范化后内容超过 %d 字节", ErrInvalid, MaxContentBytes)
	}
	return res.Content, nil
}

// parseClashContent 校验一份已规范化的 Clash YAML；返回原始 map 与 proxies 列表。
func parseClashContent(data []byte) (map[string]any, []any, error) {
	if len(data) == 0 {
		return nil, nil, fmt.Errorf("%w: 内容为空", ErrInvalid)
	}
	if len(data) > MaxContentBytes {
		return nil, nil, fmt.Errorf("%w: 内容超过 %d 字节", ErrInvalid, MaxContentBytes)
	}
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, nil, fmt.Errorf("%w: 解析 YAML 失败", ErrInvalid)
	}
	if raw == nil {
		return nil, nil, fmt.Errorf("%w: 内容不是 YAML 映射", ErrInvalid)
	}
	value, ok := raw["proxies"]
	if !ok {
		return nil, nil, fmt.Errorf("%w: 缺少 proxies", ErrInvalid)
	}
	proxies, ok := value.([]any)
	if !ok {
		return nil, nil, fmt.Errorf("%w: proxies 必须是数组", ErrInvalid)
	}
	if len(proxies) == 0 {
		return nil, nil, fmt.Errorf("%w: proxies 为空", ErrInvalid)
	}
	if len(proxies) > MaxNodes {
		return nil, nil, fmt.Errorf("%w: 节点数超过 %d", ErrInvalid, MaxNodes)
	}
	seen := make(map[string]bool, len(proxies))
	for index, item := range proxies {
		node, ok := nodeOf(item)
		if !ok {
			return nil, nil, fmt.Errorf("%w: 第 %d 个节点缺少 name 或不是映射", ErrInvalid, index+1)
		}
		if strings.TrimSpace(node.Type) == "" {
			return nil, nil, fmt.Errorf("%w: 节点 %q 缺少 type", ErrInvalid, node.Name)
		}
		if seen[node.Name] {
			return nil, nil, fmt.Errorf("%w: 节点名 %q 重复", ErrInvalid, node.Name)
		}
		seen[node.Name] = true
	}
	return raw, proxies, nil
}

// parseContent 解析并校验一份完整配置（兼容 Clash YAML 与 URI/base64 输入）。
func parseContent(data []byte) (map[string]any, []any, error) {
	normalized, err := normalizeContent(data)
	if err != nil {
		return nil, nil, err
	}
	return parseClashContent(normalized)
}

// parseNodeList 解析用户导入的节点，支持：
//   - Clash 节点列表：proxies: [...] 映射或裸节点数组（原有行为）；
//   - 明文/base64 节点 URI 列表或单个 URI；
//   - YAML/JSON 字符串数组形式的 URI 列表（如 - vless://...）。
func parseNodeList(data []byte) ([]any, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: 导入内容为空", ErrInvalid)
	}
	if len(data) > MaxContentBytes {
		return nil, fmt.Errorf("%w: 导入内容超过 %d 字节", ErrInvalid, MaxContentBytes)
	}
	text := strings.TrimSpace(string(data))
	if !strings.HasPrefix(text, "-") && !strings.HasPrefix(text, "[") && !looksLikeProxiesYAML(text) {
		nodes, _, err := subconv.ParseNodeURIs(data, nil)
		if err == nil {
			return nodesToAny(nodes), nil
		}
		if !errors.Is(err, subconv.ErrNotURIList) {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	}
	return parseYAMLNodeList(data)
}

// looksLikeProxiesYAML 判断首个非空、非注释行是否为顶层 proxies 键（避免 URI fragment 中
// 出现 "proxies:" 时把 URI 列表误判成 YAML 节点映射）。
func looksLikeProxiesYAML(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		key, _, ok := strings.Cut(t, ":")
		return ok && strings.TrimSpace(key) == "proxies"
	}
	return false
}

// parseYAMLNodeList 解析 proxies 映射或裸节点数组；对字符串数组形式尝试按 URI 列表解析。
func parseYAMLNodeList(data []byte) ([]any, error) {
	text := strings.TrimSpace(string(data))
	var list []any
	if strings.HasPrefix(text, "-") || strings.HasPrefix(text, "[") {
		if err := yaml.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("%w: 解析节点列表失败", ErrInvalid)
		}
	} else {
		var raw map[string]any
		if err := yaml.Unmarshal(data, &raw); err != nil {
			return nil, fmt.Errorf("%w: 解析 YAML 失败", ErrInvalid)
		}
		if raw == nil {
			return nil, fmt.Errorf("%w: 内容不是 YAML 映射", ErrInvalid)
		}
		value, ok := raw["proxies"]
		if !ok {
			return nil, fmt.Errorf("%w: 缺少 proxies", ErrInvalid)
		}
		list, ok = value.([]any)
		if !ok {
			return nil, fmt.Errorf("%w: proxies 必须是数组", ErrInvalid)
		}
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("%w: 没有可导入的节点", ErrInvalid)
	}
	if stringsList, ok := allStringItems(list); ok {
		nodes, _, err := subconv.ParseNodeURIs([]byte(strings.Join(stringsList, "\n")), nil)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		return nodesToAny(nodes), nil
	}
	seen := make(map[string]bool, len(list))
	for index, item := range list {
		node, ok := nodeOf(item)
		if !ok {
			return nil, fmt.Errorf("%w: 第 %d 个节点缺少 name 或不是映射", ErrInvalid, index+1)
		}
		if strings.TrimSpace(node.Type) == "" {
			return nil, fmt.Errorf("%w: 节点 %q 缺少 type", ErrInvalid, node.Name)
		}
		if seen[node.Name] {
			return nil, fmt.Errorf("%w: 导入内容中节点名 %q 重复", ErrInvalid, node.Name)
		}
		seen[node.Name] = true
	}
	return list, nil
}

// allStringItems 判断列表项是否全部为字符串；是则返回字符串切片。
func allStringItems(list []any) ([]string, bool) {
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, len(out) > 0
}

// nodesToAny 把 subconv 节点映射转为 []any。
func nodesToAny(nodes []map[string]any) []any {
	out := make([]any, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, node)
	}
	return out
}
