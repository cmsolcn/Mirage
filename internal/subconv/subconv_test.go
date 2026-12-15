package subconv

import (
	"bytes"
	"encoding/base64"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const (
	testUUID   = "00000000-0000-0000-0000-000000000000"
	testPBK    = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	testSecret = "S3CR3T-PASS-9f2a"
)

func ssLegacy(method, pass, host string, port int, frag string) string {
	payload := method + ":" + pass + "@" + host + ":" + itoa(port)
	return "ss://" + base64.StdEncoding.EncodeToString([]byte(payload)) + "#" + frag
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func mustNormalize(t *testing.T, input string) *Result {
	t.Helper()
	res, err := Normalize([]byte(input))
	if err != nil {
		t.Fatalf("Normalize 失败: %v", err)
	}
	return res
}

func decodeClash(t *testing.T, content []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal(content, &doc); err != nil {
		t.Fatalf("规范化结果不是合法 YAML: %v", err)
	}
	return doc
}

func proxyList(t *testing.T, content []byte) []any {
	t.Helper()
	doc := decodeClash(t, content)
	list, ok := doc["proxies"].([]any)
	if !ok {
		t.Fatalf("proxies 不是数组: %#v", doc["proxies"])
	}
	return list
}

func proxyByName(t *testing.T, content []byte, name string) map[string]any {
	t.Helper()
	for _, item := range proxyList(t, content) {
		node, _ := item.(map[string]any)
		if node["name"] == name {
			return node
		}
	}
	t.Fatalf("找不到节点 %q", name)
	return nil
}

func assertField(t *testing.T, node map[string]any, key string, want any) {
	t.Helper()
	got, ok := node[key]
	if !ok {
		t.Errorf("节点 %v 缺少字段 %q（期望 %#v）", node["name"], key, want)
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("节点 %v 字段 %q = %#v，期望 %#v", node["name"], key, got, want)
	}
}

func assertNoField(t *testing.T, node map[string]any, key string) {
	t.Helper()
	if _, ok := node[key]; ok {
		t.Errorf("节点 %v 不应包含字段 %q（值 %#v）", node["name"], key, node[key])
	}
}

func containsWarning(warnings []string, substr string) bool {
	for _, w := range warnings {
		if strings.Contains(w, substr) {
			return true
		}
	}
	return false
}

// TestNormalizeClashPassthrough 验证 Clash 输入按原始字节透传、不改写。
func TestNormalizeClashPassthrough(t *testing.T) {
	input := "# comment\nproxies:\n  - name: a\n    type: ss\n    server: example.com\n    port: 8388\n    cipher: aes-128-gcm\n    password: example\nproxy-groups:\n  - name: PROXY\n    type: select\n    proxies: [a, DIRECT]\nrules:\n  - MATCH,PROXY\n"
	res := mustNormalize(t, input)
	if res.Format != FormatClash {
		t.Errorf("Format = %q，期望 clash", res.Format)
	}
	if !bytes.Equal(res.Content, []byte(input)) {
		t.Error("Clash 输入应逐字节透传")
	}
	if res.Nodes != 1 {
		t.Errorf("Nodes = %d，期望 1", res.Nodes)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("Clash 输入不应有警告: %v", res.Warnings)
	}

	// BOM + CRLF 的 Clash 输入同样按原字节透传。
	bomInput := append([]byte{0xEF, 0xBB, 0xBF}, []byte("proxies:\r\n  - name: a\r\n    type: ss\r\n")...)
	res2, err := Normalize(bomInput)
	if err != nil || res2.Format != FormatClash || !bytes.Equal(res2.Content, bomInput) {
		t.Fatalf("BOM Clash 透传失败: %v format=%q", err, res2.Format)
	}
}

func TestNormalizeErrors(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantIs  error
		noValue string
	}{
		{"空内容", "  \n\t", "内容为空", ErrEmpty, ""},
		{"HTML 页面", "<!DOCTYPE html><html><body>login</body></html>", "HTML", ErrHTML, "login"},
		{"HTML 大写", "<HTML><body>x</body></HTML>", "HTML", ErrHTML, ""},
		{"只有注释", "# a\n# b\n", "无法识别", ErrUnrecognized, ""},
		{"普通文本", "hello world", "无法识别", ErrUnrecognized, ""},
		{"YAML 缺少 proxies", "foo: bar\n", "无法识别", ErrUnrecognized, ""},
		{"Clash 解析失败", "proxies: [\n  - {name: bad\n", "Clash YAML 解析失败", nil, "bad"},
		{"Clash 解析失败带密钥", "proxies: [\n  - {name: " + testSecret + "\n", "Clash YAML 解析失败", nil, testSecret},
		{"base64 非 URI", base64.StdEncoding.EncodeToString([]byte("<html>oops</html>")), "HTML", ErrHTML, "oops"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Normalize([]byte(c.input))
			if err == nil {
				t.Fatalf("期望错误，但通过了")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误 = %q，期望包含 %q", err, c.want)
			}
			if c.wantIs != nil && !strings.Contains(err.Error(), c.wantIs.Error()) {
				t.Errorf("错误 = %q，期望包含哨兵 %q", err, c.wantIs)
			}
			if c.noValue != "" && strings.Contains(err.Error(), c.noValue) {
				t.Errorf("错误泄漏了内容片段 %q: %v", c.noValue, err)
			}
		})
	}
}

// TestNormalizeBase64Variants 覆盖标准/URL-safe、带/不带 padding、换行与空白。
func TestNormalizeBase64Variants(t *testing.T) {
	plain := strings.Join([]string{
		"# comment line",
		"",
		ssLegacy("aes-256-gcm", testSecret, "example.com", 8388, "Legacy"),
		"vless://" + testUUID + "@example.com:443?encryption=none&security=reality&sni=www.example.com&fp=chrome&pbk=" + testPBK + "&sid=0123456789abcdef&flow=xtls-rprx-vision&type=tcp#Reality",
	}, "\r\n") + "\r\n"
	plainRes := mustNormalize(t, plain)
	if plainRes.Format != FormatURI || plainRes.Nodes != 2 {
		t.Fatalf("明文结果 format=%q nodes=%d", plainRes.Format, plainRes.Nodes)
	}
	raw := []byte(plain)

	encodings := []struct {
		name string
		fn   func([]byte) string
	}{
		{"std", base64.StdEncoding.EncodeToString},
		{"raw-std", base64.RawStdEncoding.EncodeToString},
		{"url-safe", base64.URLEncoding.EncodeToString},
		{"raw-url-safe", base64.RawURLEncoding.EncodeToString},
	}
	for _, enc := range encodings {
		t.Run(enc.name, func(t *testing.T) {
			body := enc.fn(raw)
			// 换行包裹 + 前后空白 + BOM。
			wrapped := "\uFEFF  " + body[:len(body)/2] + "\n" + body[len(body)/2:] + "\n"
			res, err := Normalize([]byte(wrapped))
			if err != nil {
				t.Fatalf("Normalize: %v", err)
			}
			if res.Format != FormatBase64 {
				t.Errorf("Format = %q，期望 base64", res.Format)
			}
			if res.Nodes != 2 {
				t.Errorf("Nodes = %d，期望 2", res.Nodes)
			}
			if !bytes.Equal(res.Content, plainRes.Content) {
				t.Errorf("base64 与明文规范化结果应一致")
			}
			if len(res.Warnings) != len(plainRes.Warnings) {
				t.Errorf("warnings 不一致: %v vs %v", res.Warnings, plainRes.Warnings)
			}
			// 确定性：再次转换字节一致。
			res2, err := Normalize([]byte(wrapped))
			if err != nil || !bytes.Equal(res2.Content, res.Content) {
				t.Errorf("两次转换结果不一致: %v", err)
			}
		})
	}

	// 故意制造包含 +/ 的标准 base64（使用 UTF-8 中文名称）以覆盖 URL-safe 字母表转换。
	uris := "vless://" + testUUID + "@example.com:443?security=tls&sni=example.com#中文节点/?+\r\n"
	raw2 := []byte(uris)
	for _, fn := range []func([]byte) string{base64.StdEncoding.EncodeToString, base64.RawURLEncoding.EncodeToString} {
		res, err := Normalize([]byte(fn(raw2)))
		if err != nil {
			t.Fatalf("含特殊字符的 base64 失败: %v", err)
		}
		node := proxyByName(t, res.Content, "中文节点/?+")
		if node["type"] != "vless" {
			t.Errorf("type = %v", node["type"])
		}
	}
}

// TestNormalizePlaintextTolerances 覆盖 BOM、空行、整行注释、单 URI 与 CRLF。
func TestNormalizePlaintextTolerances(t *testing.T) {
	uri := "vless://" + testUUID + "@example.com:443?security=tls&sni=example.com#solo"
	res := mustNormalize(t, "\uFEFF# header\n\n   "+uri+"  \r\n# tail\n")
	if res.Format != FormatURI || res.Nodes != 1 {
		t.Fatalf("format=%q nodes=%d", res.Format, res.Nodes)
	}
	node := proxyByName(t, res.Content, "solo")
	if node["tls"] != true || node["servername"] != "example.com" {
		t.Errorf("unexpected node: %#v", node)
	}
	// 单 URI（无列表）同样支持。
	single := mustNormalize(t, uri)
	if single.Format != FormatURI || single.Nodes != 1 {
		t.Fatalf("single: format=%q nodes=%d", single.Format, single.Nodes)
	}
}

// TestGeneratedProfile 验证 URI 来源会生成含 proxies/分组/rules 的完整 Clash 配置。
func TestGeneratedProfile(t *testing.T) {
	res := mustNormalize(t, ssLegacy("aes-256-gcm", testSecret, "example.com", 8388, "n1"))
	doc := decodeClash(t, res.Content)
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) != 1 {
		t.Fatalf("proxies = %d", len(proxies))
	}
	groups, _ := doc["proxy-groups"].([]any)
	if len(groups) != 2 {
		t.Fatalf("proxy-groups = %#v", doc["proxy-groups"])
	}
	g0, _ := groups[0].(map[string]any)
	if g0["name"] != "PROXY" || g0["type"] != "select" {
		t.Errorf("PROXY group = %#v", g0)
	}
	refs, _ := g0["proxies"].([]any)
	if len(refs) != 3 || refs[0] != "自动" || refs[1] != "DIRECT" || refs[2] != "n1" {
		t.Errorf("PROXY refs = %#v", refs)
	}
	g1, _ := groups[1].(map[string]any)
	if g1["name"] != "自动" || g1["type"] != "url-test" {
		t.Errorf("自动 group = %#v", g1)
	}
	rules, _ := doc["rules"].([]any)
	if len(rules) != 1 || rules[0] != "MATCH,PROXY" {
		t.Errorf("rules = %#v", rules)
	}
}

func TestNodeNamingAndDedupe(t *testing.T) {
	uri := func(frag string) string {
		return "vless://" + testUUID + "@example.com:443?security=tls&sni=example.com#" + frag
	}
	plain := strings.Join([]string{
		uri("dup"),
		uri("dup"),
		uri("dup%202"), // "dup 2"
		uri(""),
		uri(""),
		uri("%E4%B8%AD%E6%96%87"),
		uri("PROXY"),
		ssLegacy("aes-256-gcm", testSecret, "ss.example.com", 8388, "dup"),
	}, "\n")
	res := mustNormalize(t, plain)
	list := proxyList(t, res.Content)
	want := []string{
		"dup",
		"dup 2",
		"dup 2 2",
		"vless-example.com:443",
		"vless-example.com:443 2",
		"中文",
		"PROXY 2",
		"dup 3",
	}
	if len(list) != len(want) {
		t.Fatalf("节点数 = %d，期望 %d", len(list), len(want))
	}
	for i, item := range list {
		node, _ := item.(map[string]any)
		if node["name"] != want[i] {
			t.Errorf("节点[%d] name = %v，期望 %q", i, node["name"], want[i])
		}
	}
	// 确定性：再次转换结果一致。
	res2 := mustNormalize(t, plain)
	if !bytes.Equal(res.Content, res2.Content) {
		t.Error("节点命名/去重必须确定性")
	}
}

func TestMaxNodes(t *testing.T) {
	line := "vless://" + testUUID + "@example.com:443?security=none#n"
	build := func(n int) string {
		lines := make([]string, n)
		for i := range lines {
			lines[i] = line
		}
		return strings.Join(lines, "\n")
	}
	if _, err := Normalize([]byte(build(MaxNodes))); err != nil {
		t.Fatalf("%d 个节点应允许: %v", MaxNodes, err)
	}
	_, err := Normalize([]byte(build(MaxNodes + 1)))
	if err == nil || !strings.Contains(err.Error(), "上限") {
		t.Fatalf("超过 %d 节点应报错，得到 %v", MaxNodes, err)
	}
}

// TestErrorsRedacted 验证错误仅含行号/协议/字段名，不回显 URI 凭据。
func TestErrorsRedacted(t *testing.T) {
	secrets := []string{testSecret, testUUID, testPBK, "pin-SECRET-123", "example-secret.example.com"}
	cases := []struct {
		name       string
		input      string
		wantSubstr string
	}{
		{"vless 缺 uuid", "vless://example.com:443?security=tls#x", "vless：缺少 uuid"},
		{"vless 缺 pbk", "vless://" + testUUID + "@example.com:443?security=reality&sni=www.example.com#x", "缺少 pbk"},
		{"vless 非法端口", "vless://" + testUUID + "@example.com:notaport?security=tls#x", "port 无效"},
		{"vless 非法 security", "vless://" + testUUID + "@example.com:443?security=xtls&sni=example.com#x", "security 字段不受支持"},
		{"vless 非法 network", "vless://" + testUUID + "@example.com:443?security=tls&type=kcp&sni=example.com#x", "不受支持"},
		{"ss 非法插件", "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:"+testSecret+"@example.com:8388")) + "?plugin=evil-plugin#x", "plugin 不受支持"},
		{"ss 缺密码", "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm@"+"example.com:8388")), "userinfo 字段无效"},
		{"trojan 缺密码", "trojan://example.com:443?security=tls#x", "缺少 password"},
		{"hysteria2 缺密码", "hysteria2://example.com:443?insecure=1#x", "缺少 password"},
		{"tuic 缺密码", "tuic://" + testUUID + "@example.com:443#x", "缺少 password"},
		{"vmess 非法 base64", "vmess://" + testSecret + "!!!", "载荷不是合法 base64"},
		{"vmess 非法 JSON", "vmess://" + base64.StdEncoding.EncodeToString([]byte("{"+testSecret)), "JSON 无效"},
		{"未知协议", "wireguard://" + testSecret + "@example.com:51820#x", "不支持的协议"},
		{"混合内容", ssLegacy("aes-256-gcm", testSecret, "example.com", 8388, "ok") + "\nnot-a-uri", "不是节点 URI"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Normalize([]byte(c.input))
			if err == nil {
				t.Fatalf("期望错误，但通过了")
			}
			if !strings.Contains(err.Error(), c.wantSubstr) {
				t.Errorf("错误 = %q，期望包含 %q", err, c.wantSubstr)
			}
			for _, secret := range secrets {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("错误泄漏了凭据片段 %q: %v", secret, err)
				}
			}
			// 未知协议只报 scheme。
			if c.name == "未知协议" && !strings.Contains(err.Error(), "\"wireguard\"") {
				t.Errorf("未知协议错误应只报 scheme: %v", err)
			}
		})
	}
}

func TestWarningsDoNotLeakValues(t *testing.T) {
	uri := "vless://" + testUUID + "@example.com:443?security=tls&sni=example.com&foo=" + testSecret + "&allowInsecure=1#w"
	res := mustNormalize(t, uri)
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "allowInsecure") || !strings.Contains(joined, "skip-cert-verify: true") || !strings.Contains(joined, "中间人") {
		t.Errorf("缺少 allowInsecure 安全边界警告: %v", res.Warnings)
	}
	if !strings.Contains(joined, "忽略未知参数 foo") {
		t.Errorf("缺少未知参数警告: %v", res.Warnings)
	}
	if strings.Contains(joined, testSecret) || strings.Contains(joined, testUUID) || strings.Contains(joined, testPBK) {
		t.Errorf("警告泄漏了凭据: %v", res.Warnings)
	}
}

func TestParseNodeURIsAndReserved(t *testing.T) {
	data := []byte(ssLegacy("aes-256-gcm", testSecret, "example.com", 8388, "dup") + "\n" +
		ssLegacy("aes-256-gcm", testSecret, "example.com", 8388, "dup"))
	nodes, warnings, err := ParseURIs(data)
	if err != nil {
		t.Fatalf("ParseURIs: %v", err)
	}
	if len(nodes) != 2 || nodes[0]["name"] != "dup" || nodes[1]["name"] != "dup 2" {
		t.Fatalf("unexpected nodes: %#v", nodes)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
	// reserved 中的名称被跳过。
	nodes2, _, err := ParseNodeURIs(data, []string{"dup"})
	if err != nil {
		t.Fatalf("ParseNodeURIs reserved: %v", err)
	}
	if nodes2[0]["name"] != "dup 2" || nodes2[1]["name"] != "dup 3" {
		t.Errorf("reserved 命名 = %v, %v", nodes2[0]["name"], nodes2[1]["name"])
	}
	// Clash YAML 与裸 YAML 数组不是 URI 列表。
	if _, _, err := ParseURIs([]byte("proxies:\n  - name: a\n    type: ss\n")); err == nil || !strings.Contains(err.Error(), "不是节点 URI 列表") {
		t.Errorf("Clash 内容应返回 ErrNotURIList，得到 %v", err)
	}
	if _, _, err := ParseURIs([]byte("- name: a\n  type: ss\n")); err == nil || !strings.Contains(err.Error(), "不是节点 URI 列表") {
		t.Errorf("裸 YAML 数组应返回 ErrNotURIList，得到 %v", err)
	}
	// 未知协议仍报错。
	if _, _, err := ParseURIs([]byte("wireguard://x@example.com:51820")); err == nil || !strings.Contains(err.Error(), "wireguard") {
		t.Errorf("未知协议应报错，得到 %v", err)
	}
}

func TestAppendNodes(t *testing.T) {
	base := "proxies:\n  - name: a\n    type: ss\n    server: 127.0.0.1\n    port: 8388\n    cipher: aes-128-gcm\n    password: example\n  - name: PROXY\n    type: ss\n    server: 127.0.0.1\n    port: 8389\n    cipher: aes-128-gcm\n    password: example\nproxy-groups:\n  - name: PROXY\n    type: select\n    proxies: [a]\nrules:\n  - MATCH,PROXY\nextra-key: keep-me\n"
	addedData := ssLegacy("aes-256-gcm", testSecret, "example.com", 8388, "a") + "\n" +
		ssLegacy("aes-256-gcm", testSecret, "example.com", 8388, "PROXY") + "\n" +
		ssLegacy("aes-256-gcm", testSecret, "example.com", 8388, "new")
	out, added, warnings, err := AppendNodes([]byte(base), []byte(addedData))
	if err != nil {
		t.Fatalf("AppendNodes: %v", err)
	}
	if added != 3 || len(warnings) != 0 {
		t.Fatalf("added=%d warnings=%v", added, warnings)
	}
	doc := decodeClash(t, out)
	if doc["extra-key"] != "keep-me" {
		t.Errorf("其它顶层键未保留: %v", doc["extra-key"])
	}
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) != 5 {
		t.Fatalf("proxies = %d，期望 5", len(proxies))
	}
	var names []string
	for _, item := range proxies {
		n, _ := item.(map[string]any)
		names = append(names, n["name"].(string))
	}
	want := []string{"a", "PROXY", "a 2", "PROXY 2", "new"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v，期望 %v", names, want)
	}
	// 幂等/确定：同样输入再追加一次应得到同名后缀序列。
	out2, _, _, err := AppendNodes([]byte(base), []byte(addedData))
	if err != nil || !bytes.Equal(out, out2) {
		t.Errorf("AppendNodes 结果应确定性: %v", err)
	}
	// 支持 base64 追加数据。
	b64 := base64.StdEncoding.EncodeToString([]byte(ssLegacy("aes-256-gcm", testSecret, "example.com", 8388, "b64")))
	out3, added3, _, err := AppendNodes([]byte(base), []byte(b64))
	if err != nil || added3 != 1 || len(proxyList(t, out3)) != 3 {
		t.Errorf("base64 追加失败: added=%d err=%v", added3, err)
	}
	// 错误：内容非 Clash / 追加数据非 URI。
	if _, _, _, err := AppendNodes([]byte("foo: bar\n"), []byte(addedData)); err == nil {
		t.Error("非 Clash 内容应报错")
	}
	if _, _, _, err := AppendNodes([]byte(base), []byte("proxies: []\n")); err == nil || !strings.Contains(err.Error(), "不是节点 URI 列表") {
		t.Errorf("非 URI 追加数据应报错，得到 %v", err)
	}
}

func TestIsNodeURIAndValidate(t *testing.T) {
	valid := []string{
		"vless://" + testUUID + "@example.com:443?security=tls#n",
		ssLegacy("aes-256-gcm", testSecret, "example.com", 8388, "n"),
		"trojan://pass@example.com:443#n",
		"hysteria2://pass@example.com:443#n",
		"hy2://pass@example.com:443#n",
		"tuic://" + testUUID + ":pass@example.com:443#n",
		"socks5://user:pass@127.0.0.1:1080#n",
	}
	for _, raw := range valid {
		if !IsNodeURI(raw) {
			t.Errorf("IsNodeURI(%q) = false", raw)
		}
		if err := ValidateNodeURI(raw); err != nil {
			t.Errorf("ValidateNodeURI(%q): %v", raw, err)
		}
	}
	invalid := []string{
		"",
		"https://example.com/sub",
		"wireguard://secret@example.com:51820#n",
		"vless://example.com:443",
		"tuic://" + testUUID + "@example.com:443#n",
	}
	for _, raw := range invalid {
		if err := ValidateNodeURI(raw); err == nil {
			t.Errorf("ValidateNodeURI(%q) 应报错", raw)
		}
	}
	if IsNodeURI("https://example.com/sub") || IsNodeURI("not-a-uri") {
		t.Error("IsNodeURI 误判非节点 URI")
	}
}
