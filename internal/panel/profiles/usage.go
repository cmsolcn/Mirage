package profiles

import (
	"strconv"
	"strings"
)

// Usage 是订阅的流量与到期信息，解析自响应头 Subscription-Userinfo。
//
// 常见格式（3x-ui / 多数面板）：
//
//	upload=123; download=456; total=789; expire=1767225600
//
// 字段单位均为字节；expire 为 Unix 秒（0 表示不过期/未知）。
// Total 为 0 表示未知或无上限，前端只展示已用流量。
type Usage struct {
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
	Total    int64 `json:"total"`
	Expire   int64 `json:"expire"`
}

// ParseSubscriptionUserinfo 解析 Subscription-Userinfo 响应头。
// 空值、无法识别或缺少数值字段时返回 nil（不阻断订阅本身）。
func ParseSubscriptionUserinfo(raw string) *Usage {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	fields := make(map[string]int64, 4)
	for _, part := range strings.Split(raw, ";") {
		pair := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(pair) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(pair[0]))
		value, err := strconv.ParseInt(strings.TrimSpace(pair[1]), 10, 64)
		if err != nil || value < 0 {
			continue
		}
		switch key {
		case "upload", "download", "total", "expire":
			fields[key] = value
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return &Usage{
		Upload:   fields["upload"],
		Download: fields["download"],
		Total:    fields["total"],
		Expire:   fields["expire"],
	}
}
