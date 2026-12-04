package model

// Overlay 是 overlay.yaml 的解析结果：一份可深合并进订阅配置的配置树，
// 外加若干只在本工具内生效的数组指令（合并前会被移除，不会下发给内核）。
type Overlay struct {
	// Raw 是不含指令键的自由配置树。
	Raw map[string]any

	PrependRules       []string
	AppendRules        []string
	PrependProxies     []any
	AppendProxies      []any
	PrependProxyGroups []any
	AppendProxyGroups  []any
}
