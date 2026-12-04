package log

import "net/url"

// RedactURL 脱敏订阅/controller 等 URL：只保留 scheme 与 host（含端口），
// 路径与查询一律替换为 "/…"。解析失败时返回 "<invalid-url>"，
// 绝不能把原始字符串（可能含 sub-id 或 token）带回日志。
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Scheme == "" {
		return "<invalid-url>"
	}
	return u.Scheme + "://" + u.Host + "/…"
}

// RedactSecret 脱敏密钥类字符串：非空时一律返回 "***"。
func RedactSecret(s string) string {
	if s == "" {
		return ""
	}
	return "***"
}
