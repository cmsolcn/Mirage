package log

import "testing"

func TestRedactURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://panel.example.com:2096/abc/def", "https://panel.example.com:2096/…"},
		{"http://127.0.0.1:9090/configs?token=secret", "http://127.0.0.1:9090/…"},
		{"https://user:pass@panel.example.com/mihomo/x", "https://panel.example.com/…"},
		{"", "<invalid-url>"},
		{"panel.example.com:2096/mihomo/x", "<invalid-url>"},
		{"/relative/path", "<invalid-url>"},
	}
	for _, c := range cases {
		if got := RedactURL(c.in); got != c.want {
			t.Errorf("RedactURL(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestRedactSecret(t *testing.T) {
	if got := RedactSecret(""); got != "" {
		t.Errorf("空字符串应保持为空，得到 %q", got)
	}
	if got := RedactSecret("super-secret"); got != "***" {
		t.Errorf("非空密钥应脱敏为 ***，得到 %q", got)
	}
}
