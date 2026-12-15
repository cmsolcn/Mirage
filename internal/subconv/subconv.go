// Package subconv 将通用订阅输入规范化为 mihomo 可加载的 Clash YAML。
//
// 支持三类输入：
//   - Clash YAML（顶层含 proxies 映射）：按原始字节透传，保持既有同步/面板行为；
//   - base64 编码的节点 URI 列表（标准/URL-safe、带/不带 padding、可含换行）；
//   - 明文节点 URI 列表或单个节点 URI（ss/vless/vmess/trojan/hysteria2/hy2/tuic/socks5）。
//
// 错误与警告只包含行号、协议与字段名，不回显 URI、UUID、密码或公钥；
// 节点名来自 fragment（URL 解码）或协议字段，为空时生成确定性名称，重名按
// "name 2"、"name 3" 确定性去重。
package subconv

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const (
	// MaxNodes 是单次转换允许的最大节点数。
	MaxNodes = 5000
	// MaxInputBytes 是单次转换接受的输入上限（base64 解码前）。
	MaxInputBytes = 8 << 20
)

// Format 是识别出的输入格式。
type Format string

const (
	// FormatClash 表示输入为 Clash YAML（原字节透传）。
	FormatClash Format = "clash"
	// FormatURI 表示输入为明文节点 URI 列表或单个 URI。
	FormatURI Format = "uri"
	// FormatBase64 表示输入为 base64 编码的节点 URI 列表。
	FormatBase64 Format = "base64"
)

// 常见错误哨兵；错误文本已脱敏，可直接进入日志/API 错误消息。
var (
	// ErrEmpty 表示输入为空。
	ErrEmpty = errors.New("内容为空")
	// ErrHTML 表示输入是 HTML 页面（通常是订阅地址错误或需要登录）。
	ErrHTML = errors.New("内容看起来是 HTML 页面")
	// ErrUnrecognized 表示无法识别为 Clash YAML、base64 或节点 URI 列表。
	ErrUnrecognized = errors.New("无法识别的订阅内容")
	// ErrNotURIList 表示输入不是节点 URI 列表（面板可据此回退到 YAML 节点解析）。
	ErrNotURIList = errors.New("内容不是节点 URI 列表")
)

// Result 是 Normalize 的产物。
type Result struct {
	// Content 是规范化后的 Clash YAML；Clash 输入时为原始字节（未重排/未改写）。
	Content []byte
	// Format 是识别出的输入格式。
	Format Format
	// Nodes 是节点数（Clash 输入时为 proxies 数组长度，若无法确定则为 0）。
	Nodes int
	// Warnings 是需要提示用户的非致命问题（allowInsecure、被忽略的参数等）。
	Warnings []string
}

// defaultReservedNames 是生成默认分组/规则时占用的名称，避免节点名与之冲突。
var defaultReservedNames = []string{
	"PROXY", "自动", "DIRECT", "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE", "GLOBAL",
}

var (
	utf8BOM    = []byte{0xEF, 0xBB, 0xBF}
	yamlLineRe = regexp.MustCompile("(?i)line ([0-9]+)")
)

// Normalize 识别输入格式并返回规范化后的 Clash YAML。
//
// Clash YAML 输入按原始字节透传（Content == data），不会被重新排序或改写；
// URI 列表/base64 输入会转换为含 proxies、默认 proxy-groups 与 rules 的完整配置。
func Normalize(data []byte) (*Result, error) {
	raw, err := prepareRaw(data)
	if err != nil {
		return nil, err
	}

	isClash, count, err := detectClash(raw)
	if err != nil {
		return nil, err
	}
	if isClash {
		return &Result{Content: data, Format: FormatClash, Nodes: count}, nil
	}

	nodes, warnings, format, err := parseURIContent(raw, reservedForNormalize())
	if err != nil {
		if errors.Is(err, ErrNotURIList) {
			if yamlMappingWithoutProxies(raw) {
				return nil, fmt.Errorf("%w：Clash YAML 缺少 proxies，也不是节点 URI 列表", ErrUnrecognized)
			}
			return nil, fmt.Errorf("%w（支持 Clash YAML、base64 或明文节点 URI 列表）", ErrUnrecognized)
		}
		return nil, err
	}
	content, err := buildProfile(nodes)
	if err != nil {
		return nil, err
	}
	return &Result{Content: content, Format: format, Nodes: len(nodes), Warnings: warnings}, nil
}

// ParseNodeURIs 把明文/base64 节点 URI 列表解析为 mihomo proxies 映射。
//
// reserved 中的名称视为已占用，重名节点按确定性后缀改名（面板节点导入传 nil，
// 以便把重名交给冲突/覆盖流程处理）。Clash YAML 或其他内容返回 ErrNotURIList。
func ParseNodeURIs(data []byte, reserved []string) ([]map[string]any, []string, error) {
	raw, err := prepareRaw(data)
	if err != nil {
		return nil, nil, err
	}
	isClash, _, err := detectClash(raw)
	if err != nil {
		return nil, nil, err
	}
	if isClash {
		return nil, nil, ErrNotURIList
	}
	nodes, warnings, _, err := parseURIContent(raw, copyNameSet(reserved))
	if err != nil {
		return nil, nil, err
	}
	return nodes, warnings, nil
}

// ParseURIs 是 ParseNodeURIs(data, nil) 的简写。
func ParseURIs(data []byte) ([]map[string]any, []string, error) {
	return ParseNodeURIs(data, nil)
}

// AppendNodes 把 URI 节点（明文/base64 列表或单个 URI）追加到 Clash YAML 文档。
//
// 现有 proxies 与其它顶层键保持语义不变，节点顺序为“原有节点 + 追加节点”；
// 追加节点与现有节点/分组/内置策略重名时按确定性后缀改名。输出为确定性 YAML。
func AppendNodes(content, nodeData []byte) ([]byte, int, []string, error) {
	raw, err := prepareRaw(content)
	if err != nil {
		return nil, 0, nil, err
	}
	isClash, _, err := detectClash(raw)
	if err != nil {
		return nil, 0, nil, err
	}
	if !isClash {
		return nil, 0, nil, fmt.Errorf("%w：待追加内容不是 Clash YAML（缺少 proxies）", ErrUnrecognized)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, 0, nil, fmt.Errorf("Clash YAML 解析失败")
	}
	proxiesAny, ok := doc["proxies"].([]any)
	if !ok {
		return nil, 0, nil, fmt.Errorf("Clash YAML 的 proxies 必须是数组")
	}
	if len(proxiesAny) > MaxNodes {
		return nil, 0, nil, fmt.Errorf("节点数超过 %d 上限", MaxNodes)
	}

	reserved := reservedForNormalize()
	for _, item := range proxiesAny {
		if m, ok := item.(map[string]any); ok {
			if name, ok := m["name"].(string); ok {
				reserved[name] = true
			}
		}
	}
	if groups, ok := doc["proxy-groups"].([]any); ok {
		for _, item := range groups {
			if m, ok := item.(map[string]any); ok {
				if name, ok := m["name"].(string); ok {
					reserved[name] = true
				}
			}
		}
	}

	incoming, warnings, _, err := parseURIContent(nodeData, reserved)
	if err != nil {
		if errors.Is(err, ErrNotURIList) {
			return nil, 0, nil, fmt.Errorf("%w：追加内容不是节点 URI 列表", ErrNotURIList)
		}
		return nil, 0, nil, err
	}
	if len(proxiesAny)+len(incoming) > MaxNodes {
		return nil, 0, nil, fmt.Errorf("节点数超过 %d 上限", MaxNodes)
	}
	merged := make([]any, 0, len(proxiesAny)+len(incoming))
	merged = append(merged, proxiesAny...)
	for _, node := range incoming {
		merged = append(merged, node)
	}
	doc["proxies"] = merged
	rendered, err := marshalYAML(doc)
	if err != nil {
		return nil, 0, nil, err
	}
	return rendered, len(incoming), warnings, nil
}

// IsNodeURI 判断 raw 是否以受支持的节点 URI scheme 开头（不校验字段完整性）。
func IsNodeURI(raw string) bool {
	scheme, ok := uriScheme(strings.TrimSpace(raw))
	return ok && supportedSchemes[scheme]
}

// ValidateNodeURI 校验单个节点 URI；错误文本只含协议/字段名，不回显原值。
func ValidateNodeURI(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return &nodeError{msg: "不是节点 URI"}
	}
	_, _, err := parseSingleNode(raw, 0, newNameSet(nil))
	return err
}

// prepareRaw 做大小、空内容、BOM 与 HTML 检查，返回去掉 BOM 的原始字节。
func prepareRaw(data []byte) ([]byte, error) {
	if len(data) > MaxInputBytes {
		return nil, fmt.Errorf("内容超过 %d MiB 上限", MaxInputBytes>>20)
	}
	raw := bytes.TrimPrefix(data, utf8BOM)
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, ErrEmpty
	}
	if isHTML(raw) {
		return nil, fmt.Errorf("%w（请检查订阅地址或内容）", ErrHTML)
	}
	return raw, nil
}

// isHTML 判断内容是否为 HTML/XML 页面（trim 后以 "<" 开头即视为标记语言页面，
// 与 fetch 层一致；base64 解码后同样适用）。
func isHTML(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) > 0 && trimmed[0] == '<'
}

// detectClash 判断输入是否为“顶层映射含 proxies 键”的 Clash YAML。
// 返回 proxies 数组长度（若 proxies 不是数组则为 0）。
// 仅当 YAML 语法错误且文本看起来像 Clash（以 proxies:/rules: 等开头）时返回错误，
// 错误文本只带行号，不回显原文。
func detectClash(raw []byte) (bool, int, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		if looksLikeClash(raw) {
			return false, 0, clashSyntaxError(err)
		}
		return false, 0, nil
	}
	if len(doc.Content) == 0 {
		return false, 0, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return false, 0, nil
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Kind == yaml.ScalarNode && root.Content[i].Value == "proxies" {
			count := 0
			if root.Content[i+1].Kind == yaml.SequenceNode {
				count = len(root.Content[i+1].Content)
			}
			return true, count, nil
		}
	}
	return false, 0, nil
}

// looksLikeClash 判断 YAML 解析失败的内容是否意图为 Clash 配置。
func looksLikeClash(raw []byte) bool {
	for _, line := range strings.Split(string(raw), "\n") {
		t := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "---") || strings.HasPrefix(t, "%YAML") {
			return true
		}
		key, _, ok := strings.Cut(t, ":")
		if !ok {
			return false
		}
		switch strings.TrimSpace(key) {
		case "proxies", "proxy-groups", "rules", "mixed-port", "port", "socks-port", "external-controller", "mode":
			return true
		}
		return false
	}
	return false
}

// clashSyntaxError 把 yaml.v3 语法错误压缩为只有行号的脱敏错误。
func clashSyntaxError(err error) error {
	if m := yamlLineRe.FindStringSubmatch(err.Error()); len(m) == 2 {
		return fmt.Errorf("Clash YAML 解析失败（第 %s 行）", m[1])
	}
	return fmt.Errorf("Clash YAML 解析失败")
}

// yamlMappingWithoutProxies 判断内容是否为（语法合法的）YAML 映射但缺少 proxies。
func yamlMappingWithoutProxies(raw []byte) bool {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil || len(doc.Content) == 0 {
		return false
	}
	return doc.Content[0].Kind == yaml.MappingNode
}

// parseURIContent 尝试把内容识别为明文 URI 列表或 base64 URI 列表。
// reserved 为已占用的节点名集合。Clash YAML / 其它内容返回 ErrNotURIList。
func parseURIContent(raw []byte, reserved map[string]bool) ([]map[string]any, []string, Format, error) {
	if containsURILine(raw) {
		nodes, warnings, err := parseURIList(raw, reserved)
		if err != nil {
			return nil, nil, "", err
		}
		return nodes, warnings, FormatURI, nil
	}
	if decoded, ok := decodeSubscriptionBase64(raw); ok {
		decoded = bytes.TrimPrefix(decoded, utf8BOM)
		if isHTML(decoded) {
			return nil, nil, "", fmt.Errorf("%w（base64 解码后）", ErrHTML)
		}
		if !containsURILine(decoded) {
			return nil, nil, "", fmt.Errorf("%w：base64 解码后不是节点 URI 列表", ErrNotURIList)
		}
		nodes, warnings, err := parseURIList(decoded, reserved)
		if err != nil {
			return nil, nil, "", wrapBase64Error(err)
		}
		return nodes, warnings, FormatBase64, nil
	}
	return nil, nil, "", ErrNotURIList
}

// containsURILine 判断是否存在非空、非注释且含 "://" 的行。
func containsURILine(raw []byte) bool {
	for _, line := range strings.Split(string(raw), "\n") {
		t := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.Contains(t, "://") {
			return true
		}
	}
	return false
}

// decodeSubscriptionBase64 容忍标准/URL-safe、带/不带 padding 与换行/空白。
// 只用 ASCII base64 字符集；任何其它字符都视为“不是 base64”。
func decodeSubscriptionBase64(raw []byte) ([]byte, bool) {
	var b strings.Builder
	b.Grow(len(raw))
	for _, ch := range raw {
		switch {
		case ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '\v' || ch == '\f':
			continue
		case (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '+' || ch == '/' || ch == '=':
			b.WriteByte(ch)
		case ch == '-':
			b.WriteByte('+')
		case ch == '_':
			b.WriteByte('/')
		default:
			return nil, false
		}
	}
	text := strings.TrimRight(b.String(), "=")
	if text == "" || strings.Contains(text, "=") {
		return nil, false
	}
	switch len(text) % 4 {
	case 1:
		return nil, false
	case 2:
		text += "=="
	case 3:
		text += "="
	}
	decoded, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(decoded) == 0 || !utf8.Valid(decoded) {
		return nil, false
	}
	return decoded, true
}

// parseURIList 解析明文 URI 行：忽略空行与整行注释（# 开头），容忍 CRLF。
func parseURIList(raw []byte, reserved map[string]bool) ([]map[string]any, []string, error) {
	type entry struct {
		line int
		uri  string
	}
	var entries []entry
	for i, line := range strings.Split(string(raw), "\n") {
		t := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if !strings.Contains(t, "://") {
			return nil, nil, &nodeError{line: i + 1, msg: "不是节点 URI"}
		}
		entries = append(entries, entry{line: i + 1, uri: t})
	}
	if len(entries) == 0 {
		return nil, nil, ErrNotURIList
	}
	if len(entries) > MaxNodes {
		return nil, nil, fmt.Errorf("节点数超过 %d 上限", MaxNodes)
	}
	used := newNameSet(nil)
	for name := range reserved {
		used[name] = true
	}
	nodes := make([]map[string]any, 0, len(entries))
	var warnings []string
	for _, e := range entries {
		node, warns, err := parseSingleNode(e.uri, e.line, used)
		if err != nil {
			return nil, nil, err
		}
		nodes = append(nodes, node)
		warnings = append(warnings, warns...)
	}
	return nodes, warnings, nil
}

// wrapBase64Error 将 base64 解码后的节点错误标注来源，同时保留行号信息。
func wrapBase64Error(err error) error {
	var ne *nodeError
	if errors.As(err, &ne) {
		return fmt.Errorf("base64 解码后%s", err.Error())
	}
	return err
}

// buildProfile 由节点生成完整 Clash YAML：proxies + 默认分组 PROXY/自动 + MATCH,PROXY。
// 默认分组与 merge 的 D9 规则一致，使 URI 来源的配置可直接被 mihomo 加载或被 sync 合并。
func buildProfile(nodes []map[string]any) ([]byte, error) {
	names := make([]any, 0, len(nodes))
	for _, node := range nodes {
		names = append(names, node["name"])
	}
	autoProxies := append([]any(nil), names...)
	proxyProxies := make([]any, 0, len(names)+2)
	proxyProxies = append(proxyProxies, "自动", "DIRECT")
	proxyProxies = append(proxyProxies, names...)

	doc := map[string]any{
		"proxies": nodes,
		"proxy-groups": []any{
			map[string]any{
				"name":    "PROXY",
				"type":    "select",
				"proxies": proxyProxies,
			},
			map[string]any{
				"name":      "自动",
				"type":      "url-test",
				"url":       "http://www.gstatic.com/generate_204",
				"interval":  300,
				"tolerance": 50,
				"proxies":   autoProxies,
			},
		},
		"rules": []any{"MATCH,PROXY"},
	}
	return marshalYAML(doc)
}

// marshalYAML 确定性渲染（2 空格缩进、末尾换行；yaml.v3 对 map 键排序）。
func marshalYAML(doc any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("渲染 Clash YAML 失败")
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("渲染 Clash YAML 失败")
	}
	out := buf.Bytes()
	if !bytes.HasSuffix(out, []byte("\n")) {
		out = append(out, '\n')
	}
	return out, nil
}

// reservedForNormalize 返回生成完整配置时预留的名称集合（内置策略与默认分组名）。
func reservedForNormalize() map[string]bool {
	used := make(map[string]bool, len(defaultReservedNames))
	for _, name := range defaultReservedNames {
		used[name] = true
	}
	return used
}

// newNameSet 构造节点名占用集合（nil 安全）。
func newNameSet(reserved []string) map[string]bool {
	used := make(map[string]bool, len(reserved))
	for _, name := range reserved {
		used[name] = true
	}
	return used
}

func copyNameSet(reserved []string) map[string]bool {
	return newNameSet(reserved)
}

// uniqueName 返回可用节点名：base 已被占用时依次尝试 "base 2"、"base 3"…
func uniqueName(base string, used map[string]bool) string {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "node"
	}
	if used == nil {
		used = map[string]bool{}
	}
	if !used[base] {
		used[base] = true
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s %d", base, i)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}

// unknownParamsWarning 汇总未被协议消费的查询参数名（不含值），便于上层提示。
func unknownParamsWarning(line int, proto string, q map[string]string, known map[string]bool) string {
	var unknown []string
	for key := range q {
		if !known[key] {
			unknown = append(unknown, sanitizeParamName(key))
		}
	}
	if len(unknown) == 0 {
		return ""
	}
	sort.Strings(unknown)
	return warnf(line, proto, "忽略未知参数 %s", strings.Join(unknown, "、"))
}

// sanitizeParamName 限制参数名展示字符集与长度，避免把任意值写进警告。
func sanitizeParamName(name string) string {
	if name == "" {
		return "<empty>"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
		if b.Len() >= 32 {
			break
		}
	}
	if b.Len() == 0 {
		return "<param>"
	}
	return b.String()
}
