// Package profiles 管理面板的订阅档案（Profile）与节点导入/导出（P9）。
//
// 一个 Profile 是「一份节点来源 + 其完整配置快照」：remote 类型通过订阅 URL
// 拉取，manual 类型直接粘贴 YAML。节点导入/导出只操作快照里的 proxies 列表，
// 不会直接写 live 配置；写 live 仍必须走 sync 流水线或 P3 配置安全下发（D15）。
package profiles

import (
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	// MaxContentBytes 是单个 Profile 快照的最大字节数（5 MiB）。
	MaxContentBytes = 5 << 20
	// MaxNodes 是单个 Profile 允许的最大节点数。
	MaxNodes = 5000
	// TypeRemote 表示通过订阅 URL 拉取。
	TypeRemote = "remote"
	// TypeManual 表示手动粘贴/导入。
	TypeManual = "manual"
)

// 常见错误。
var (
	ErrNotFound = errors.New("订阅档案不存在")
	ErrInvalid  = errors.New("订阅内容无效")
	ErrConflict = errors.New("节点重名")
)

// Summary 是订阅档案的列表视图（不含配置内容）。
type Summary struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	URL           string `json:"url,omitempty"`
	UserAgent     string `json:"user_agent,omitempty"`
	IntervalHours int    `json:"interval_hours"`
	UpdatedAt     string `json:"updated_at,omitempty"`
	CreatedAt     string `json:"created_at"`
	LastError     string `json:"last_error,omitempty"`
	NodeCount     int    `json:"node_count"`
	// SubPath 是面板内置订阅地址（相对路径，形如 /sub/<token>）。
	SubPath string `json:"sub_path"`
	// Usage 是订阅流量/到期信息（来自 Subscription-Userinfo 响应头，可能为空）。
	Usage *Usage `json:"usage,omitempty"`
}

// Node 是节点摘要。
type Node struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Detail 是订阅档案详情（含节点摘要与内置订阅地址）。
type Detail struct {
	Summary
	Nodes []Node `json:"nodes"`
}

// Input 是创建订阅档案的参数。
type Input struct {
	Name          string
	Type          string
	URL           string
	UserAgent     string
	IntervalHours int
	Content       []byte
	// Userinfo 是 Subscription-Userinfo 响应头原始值（仅 remote 拉取时提供）。
	Userinfo string
	// SubToken 是可选的内置订阅 token（32 位小写 hex）；备份恢复时用于保留原订阅链接，
	// 为空/非法/冲突时自动生成新的 token。
	SubToken string
}

// Update 是更新订阅档案的参数（nil 表示不变）。
type Update struct {
	Name          *string
	URL           *string
	UserAgent     *string
	IntervalHours *int
}

// AddResult 是节点导入结果。
type AddResult struct {
	Added     int `json:"added"`
	Replaced  int `json:"replaced"`
	NodeCount int `json:"node_count"`
}

// Store 是订阅档案仓库。
type Store interface {
	List() ([]Summary, error)
	Get(id string) (Detail, error)
	Create(in Input) (Detail, error)
	Update(id string, in Update) (Detail, error)
	Delete(id string) error
	// ReplaceContent 用新拉取的订阅内容与响应头元数据替换快照（remote 刷新）。
	// intervalHours 来自 Profile-Update-Interval；<=0 表示响应头缺失，保留档案原值。
	ReplaceContent(id string, content []byte, userinfo string, intervalHours int) (Detail, error)
	AddNodes(id string, nodeYAML []byte, replace bool) (AddResult, error)
	RemoveNode(id, name string) (Detail, error)
	// ExportNodes 导出节点列表：format=json|yaml。
	ExportNodes(id, format string) ([]byte, error)
	// Subscription 返回该档案的完整配置 YAML（内置订阅内容）。
	Subscription(id string) ([]byte, error)
	// ByToken 按内置订阅 token 返回内容（公开端点用）。
	ByToken(token string) ([]byte, error)
	// Duplicate 复制档案（新 ID、新内置订阅 token、独立快照副本）；名称追加「 (副本)」。
	Duplicate(id string) (Detail, error)
	// ExportAllNodes 导出全部档案的节点（YAML/JSON，仅节点，不含订阅 URL/token/用量）。
	ExportAllNodes(format string) ([]byte, error)
}

// NodesExportKind 是全局节点导出文件的 kind 标识。
const NodesExportKind = "mirage-profiles-nodes"

// NodesExportProfile 是全局节点导出中单个档案的节点集合（仅节点，不含 URL/token）。
type NodesExportProfile struct {
	Name    string `json:"name" yaml:"name"`
	Type    string `json:"type" yaml:"type"`
	Proxies []any  `json:"proxies" yaml:"proxies"`
}

// NodesExport 是全部订阅档案的节点导出（O4/F4：全局节点导出）。
type NodesExport struct {
	Schema     int                  `json:"schema" yaml:"schema"`
	Kind       string               `json:"kind" yaml:"kind"`
	ExportedAt string               `json:"exported_at" yaml:"exported_at"`
	Profiles   []NodesExportProfile `json:"profiles" yaml:"profiles"`
}

// record 是磁盘上的完整记录。
type record struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	URL           string `json:"url,omitempty"`
	UserAgent     string `json:"user_agent,omitempty"`
	IntervalHours int    `json:"interval_hours"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at,omitempty"`
	LastError     string `json:"last_error,omitempty"`
	Userinfo      string `json:"userinfo,omitempty"`
	SubToken      string `json:"sub_token"`
	Content       []byte `json:"content"`
}

func (r *record) summary() Summary {
	return Summary{
		ID: r.ID, Name: r.Name, Type: r.Type, URL: r.URL, UserAgent: r.UserAgent,
		IntervalHours: r.IntervalHours, UpdatedAt: r.UpdatedAt, CreatedAt: r.CreatedAt,
		LastError: r.LastError, NodeCount: countNodes(r.Content), SubPath: "/sub/" + r.SubToken,
		Usage: ParseSubscriptionUserinfo(r.Userinfo),
	}
}

func (r *record) detail() Detail {
	return Detail{Summary: r.summary(), Nodes: nodeList(r.Content)}
}

func countNodes(content []byte) int {
	_, proxies, err := parseContent(content)
	if err != nil {
		return 0
	}
	return len(proxies)
}

func nodeList(content []byte) []Node {
	_, proxies, err := parseContent(content)
	if err != nil {
		return nil
	}
	nodes := make([]Node, 0, len(proxies))
	for _, item := range proxies {
		if node, ok := nodeOf(item); ok {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

func nodeOf(item any) (Node, bool) {
	m, ok := item.(map[string]any)
	if !ok {
		return Node{}, false
	}
	name, _ := m["name"].(string)
	typ, _ := m["type"].(string)
	if strings.TrimSpace(name) == "" {
		return Node{}, false
	}
	return Node{Name: name, Type: typ}, true
}

// parseContent 解析并校验一份完整配置；返回原始 map 与 proxies 列表。
func parseContent(data []byte) (map[string]any, []any, error) {
	if len(data) == 0 {
		return nil, nil, fmt.Errorf("%w: 内容为空", ErrInvalid)
	}
	if len(data) > MaxContentBytes {
		return nil, nil, fmt.Errorf("%w: 内容超过 %d 字节", ErrInvalid, MaxContentBytes)
	}
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, nil, fmt.Errorf("%w: 解析 YAML 失败: %v", ErrInvalid, err)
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

// parseNodeList 解析用户导入的节点（支持 proxies: [...] 或裸数组）。
func parseNodeList(data []byte) ([]any, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: 导入内容为空", ErrInvalid)
	}
	if len(data) > MaxContentBytes {
		return nil, fmt.Errorf("%w: 导入内容超过 %d 字节", ErrInvalid, MaxContentBytes)
	}
	text := strings.TrimSpace(string(data))
	var list []any
	if strings.HasPrefix(text, "-") || strings.HasPrefix(text, "[") {
		if err := yaml.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("%w: 解析节点列表失败: %v", ErrInvalid, err)
		}
	} else {
		var raw map[string]any
		if err := yaml.Unmarshal(data, &raw); err != nil {
			return nil, fmt.Errorf("%w: 解析 YAML 失败: %v", ErrInvalid, err)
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

// renderContent 渲染配置（yaml.v3 稳定键序；不含指令键）。
func renderContent(raw map[string]any) ([]byte, error) {
	data, err := yaml.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: 渲染 YAML 失败: %v", ErrInvalid, err)
	}
	return data, nil
}

// addNodes 合并节点：返回新内容、新增/替换数量。
func addNodes(content, nodeYAML []byte, replace bool) ([]byte, int, int, error) {
	raw, proxies, err := parseContent(content)
	if err != nil {
		return nil, 0, 0, err
	}
	incoming, err := parseNodeList(nodeYAML)
	if err != nil {
		return nil, 0, 0, err
	}
	index := make(map[string]int, len(proxies))
	for i, item := range proxies {
		if node, ok := nodeOf(item); ok {
			index[node.Name] = i
		}
	}
	added, replaced := 0, 0
	var conflicts []string
	for _, item := range incoming {
		node, _ := nodeOf(item)
		position, exists := index[node.Name]
		if exists {
			if !replace {
				conflicts = append(conflicts, node.Name)
				continue
			}
			proxies[position] = item
			replaced++
			continue
		}
		proxies = append(proxies, item)
		index[node.Name] = len(proxies) - 1
		added++
	}
	if len(conflicts) > 0 {
		return nil, 0, 0, fmt.Errorf("%w: %s（可用 replace=true 覆盖）", ErrConflict, strings.Join(conflicts, ", "))
	}
	if len(proxies) > MaxNodes {
		return nil, 0, 0, fmt.Errorf("%w: 节点数超过 %d", ErrInvalid, MaxNodes)
	}
	raw["proxies"] = proxies
	rendered, err := renderContent(raw)
	if err != nil {
		return nil, 0, 0, err
	}
	return rendered, added, replaced, nil
}

// removeNode 删除指定节点。
func removeNode(content []byte, name string) ([]byte, error) {
	raw, proxies, err := parseContent(content)
	if err != nil {
		return nil, err
	}
	kept := make([]any, 0, len(proxies))
	found := false
	for _, item := range proxies {
		node, _ := nodeOf(item)
		if node.Name == name {
			found = true
			continue
		}
		kept = append(kept, item)
	}
	if !found {
		return nil, fmt.Errorf("%w: 节点 %q", ErrNotFound, name)
	}
	raw["proxies"] = kept
	return renderContent(raw)
}

// exportNodes 导出 nodes（json 或 yaml）。
func exportNodes(content []byte, format string) ([]byte, error) {
	_, proxies, err := parseContent(content)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(format) {
	case "", "yaml", "yml":
		return renderContent(map[string]any{"proxies": proxies})
	case "json":
		data, err := json.MarshalIndent(proxies, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("导出 JSON: %w", err)
		}
		return append(data, '\n'), nil
	default:
		return nil, fmt.Errorf("%w: 不支持的导出格式 %q", ErrInvalid, format)
	}
}

// renderNodesExport 把全局节点导出渲染为 YAML 或 JSON。
func renderNodesExport(export NodesExport, format string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "yaml", "yml":
		data, err := yaml.Marshal(export)
		if err != nil {
			return nil, fmt.Errorf("渲染节点导出 YAML: %w", err)
		}
		return data, nil
	case "json":
		data, err := json.MarshalIndent(export, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("渲染节点导出 JSON: %w", err)
		}
		return append(data, '\n'), nil
	default:
		return nil, fmt.Errorf("%w: 不支持的导出格式 %q", ErrInvalid, format)
	}
}

func newID() (string, error) {
	buf := make([]byte, 4)
	if _, err := randRead(buf); err != nil {
		return "", err
	}
	return "p-" + hex.EncodeToString(buf), nil
}

func newToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := randRead(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

func randRead(buf []byte) (int, error) { return crand.Read(buf) }
