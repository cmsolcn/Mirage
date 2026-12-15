package subconv

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func vmessURI(t *testing.T, obj map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(obj)
	if err != nil {
		t.Fatalf("marshal vmess JSON: %v", err)
	}
	return "vmess://" + base64.RawStdEncoding.EncodeToString(raw)
}

func TestSSProtocol(t *testing.T) {
	// legacy: ss://base64(method:password@host:port)#name
	legacy := ssLegacy("aes-256-gcm", testSecret, "ss.example.com", 8388, "Legacy%20Node")
	res := mustNormalize(t, legacy)
	node := proxyByName(t, res.Content, "Legacy Node")
	assertField(t, node, "type", "ss")
	assertField(t, node, "server", "ss.example.com")
	assertField(t, node, "port", 8388)
	assertField(t, node, "cipher", "aes-256-gcm")
	assertField(t, node, "password", testSecret)
	assertField(t, node, "udp", true)
	assertNoField(t, node, "plugin")

	// SIP002: ss://base64(method:password)@host:port
	userinfo := base64.RawURLEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:" + testSecret))
	sip := "ss://" + userinfo + "@ss.example.com:8388#SIP002"
	node = proxyByName(t, mustNormalize(t, sip).Content, "SIP002")
	assertField(t, node, "cipher", "chacha20-ietf-poly1305")
	assertField(t, node, "password", testSecret)

	// 明文 userinfo（密码 percent-encoded，含 @ 与 :）。
	plain := "ss://aes-128-gcm:p%40ss%3Aword@ss.example.com:8388#Plain"
	node = proxyByName(t, mustNormalize(t, plain).Content, "Plain")
	assertField(t, node, "cipher", "aes-128-gcm")
	assertField(t, node, "password", "p@ss:word")

	// 旧式 + plugin（obfs-local）。
	obfs := "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:"+testSecret+"@ss.example.com:8388")) +
		"?plugin=" + url.QueryEscape("obfs-local;obfs=http;obfs-host=cdn.example.com") + "#Obfs"
	node = proxyByName(t, mustNormalize(t, obfs).Content, "Obfs")
	assertField(t, node, "plugin", "obfs")
	assertField(t, node, "plugin-opts", map[string]any{"mode": "http", "host": "cdn.example.com"})

	// SIP002 + v2ray-plugin。
	v2 := "ss://" + userinfo + "@ss.example.com:8388/?plugin=" +
		url.QueryEscape("v2ray-plugin;mode=websocket;tls;host=cdn.example.com;path=/ws") + "#V2"
	node = proxyByName(t, mustNormalize(t, v2).Content, "V2")
	assertField(t, node, "plugin", "v2ray-plugin")
	assertField(t, node, "plugin-opts", map[string]any{"mode": "websocket", "tls": true, "host": "cdn.example.com", "path": "/ws"})

	// 未知 plugin → 明确报错且不回显凭据。
	bad := "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:"+testSecret+"@ss.example.com:8388")) + "?plugin=unknown-plugin#x"
	_, err := Normalize([]byte(bad))
	if err == nil || !strings.Contains(err.Error(), "plugin 不受支持") {
		t.Fatalf("未知 plugin 应报错，得到 %v", err)
	}
	if strings.Contains(err.Error(), testSecret) {
		t.Errorf("错误泄漏密码: %v", err)
	}

	// 错误：缺 method/password/host/port。
	badCases := []struct {
		uri  string
		want string
	}{
		{"ss://" + base64.StdEncoding.EncodeToString([]byte(":"+testSecret+"@example.com:8388")) + "#x", "userinfo 字段无效"},
		{"ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:@example.com:8388")) + "#x", "userinfo 字段无效"},
		{"ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:"+testSecret+"@:8388")) + "#x", "host 无效"},
		{"ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:"+testSecret+"@example.com:99999")) + "#x", "port 无效"},
		{"ss://not-base64!!!#x", "userinfo 字段无效"},
	}
	for _, c := range badCases {
		_, err := Normalize([]byte(c.uri))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err=%v，期望包含 %q", c.uri, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), testSecret) {
			t.Errorf("错误泄漏密码: %v", err)
		}
	}
}

func TestVlessProtocol(t *testing.T) {
	// reality + tcp + vision（与真实样本同构的合成数据）。
	reality := "vless://" + testUUID + "@node.example.com:443?encryption=none&flow=xtls-rprx-vision&fp=chrome&pbk=" + testPBK + "&security=reality&sid=0123456789abcdef&sni=www.example.com&type=tcp#Reality%20Node"
	res := mustNormalize(t, reality)
	node := proxyByName(t, res.Content, "Reality Node")
	assertField(t, node, "type", "vless")
	assertField(t, node, "server", "node.example.com")
	assertField(t, node, "port", 443)
	assertField(t, node, "uuid", testUUID)
	assertField(t, node, "udp", true)
	assertField(t, node, "tls", true)
	assertField(t, node, "servername", "www.example.com")
	assertField(t, node, "flow", "xtls-rprx-vision")
	assertField(t, node, "client-fingerprint", "chrome")
	assertField(t, node, "network", "tcp")
	assertField(t, node, "reality-opts", map[string]any{"public-key": testPBK, "short-id": "0123456789abcdef"})
	if len(res.Warnings) != 0 {
		t.Errorf("正常 reality 不应有警告: %v", res.Warnings)
	}

	// reality + spx + 缺 fp → 两条提示。
	spx := "vless://" + testUUID + "@node.example.com:443?security=reality&pbk=" + testPBK + "&sid=abcd&spx=%2Fprobe&sni=www.example.com#Spx"
	res = mustNormalize(t, spx)
	node = proxyByName(t, res.Content, "Spx")
	realityOpts, _ := node["reality-opts"].(map[string]any)
	if realityOpts["spider-x"] != "/probe" {
		t.Errorf("spider-x = %#v", realityOpts["spider-x"])
	}
	if !containsWarning(res.Warnings, "spider-x") || !containsWarning(res.Warnings, "fp") {
		t.Errorf("期望 spx/fp 警告，得到 %v", res.Warnings)
	}

	// none + tcp，无 TLS 字段。
	plain := "vless://" + testUUID + "@node.example.com:80?encryption=none&security=none&type=tcp#Plain"
	node = proxyByName(t, mustNormalize(t, plain).Content, "Plain")
	assertNoField(t, node, "tls")
	assertNoField(t, node, "servername")

	// tls + ws + host/path + alpn + allowInsecure。
	ws := "vless://" + testUUID + "@ws.example.com:443?security=tls&sni=ws.example.com&type=ws&host=cdn.example.com&path=%2Fws&fp=firefox&alpn=h2,http%2F1.1&allowInsecure=1#WS"
	res = mustNormalize(t, ws)
	node = proxyByName(t, res.Content, "WS")
	assertField(t, node, "tls", true)
	assertField(t, node, "network", "ws")
	assertField(t, node, "ws-opts", map[string]any{"path": "/ws", "headers": map[string]any{"Host": "cdn.example.com"}})
	assertField(t, node, "skip-cert-verify", true)
	assertField(t, node, "alpn", []any{"h2", "http/1.1"})
	if !containsWarning(res.Warnings, "中间人") {
		t.Errorf("allowInsecure 应有安全边界警告: %v", res.Warnings)
	}

	// grpc。
	grpc := "vless://" + testUUID + "@grpc.example.com:443?security=tls&sni=grpc.example.com&type=grpc&serviceName=my-service&mode=gun#GRPC"
	node = proxyByName(t, mustNormalize(t, grpc).Content, "GRPC")
	assertField(t, node, "network", "grpc")
	assertField(t, node, "grpc-opts", map[string]any{"grpc-service-name": "my-service"})

	// http 与 h2 的 opts。
	httpURI := "vless://" + testUUID + "@h.example.com:80?security=none&type=http&host=a.example.com,b.example.com&path=%2Fh#HTTP"
	node = proxyByName(t, mustNormalize(t, httpURI).Content, "HTTP")
	assertField(t, node, "network", "http")
	assertField(t, node, "http-opts", map[string]any{
		"method":  "GET",
		"path":    []any{"/h"},
		"headers": map[string]any{"Host": []any{"a.example.com", "b.example.com"}},
	})
	h2URI := "vless://" + testUUID + "@h2.example.com:443?security=tls&sni=h2.example.com&type=h2&host=a.example.com,b.example.com&path=%2Fh2#H2"
	node = proxyByName(t, mustNormalize(t, h2URI).Content, "H2")
	assertField(t, node, "network", "h2")
	assertField(t, node, "h2-opts", map[string]any{"path": "/h2", "host": []any{"a.example.com", "b.example.com"}})

	// 参数回退：sni 缺省取 host；packetEncoding 映射；未知参数警告；allowInsecure 在 reality/none 下忽略。
	fallback := "vless://" + testUUID + "@fb.example.com:443?security=tls&type=ws&host=cdn.example.com&path=%2Fws&packetEncoding=xudp&foo=bar#Fallback"
	res = mustNormalize(t, fallback)
	node = proxyByName(t, res.Content, "Fallback")
	assertField(t, node, "servername", "cdn.example.com")
	assertField(t, node, "packet-encoding", "xudp")
	if !containsWarning(res.Warnings, "忽略未知参数 foo") {
		t.Errorf("缺少未知参数警告: %v", res.Warnings)
	}
	res = mustNormalize(t, "vless://"+testUUID+"@r.example.com:443?security=reality&pbk="+testPBK+"&sid=aa&sni=www.example.com&fp=chrome&allowInsecure=1#R")
	node = proxyByName(t, res.Content, "R")
	assertNoField(t, node, "skip-cert-verify")
	if !containsWarning(res.Warnings, "reality 模式不使用 allowInsecure") {
		t.Errorf("reality allowInsecure 应提示忽略: %v", res.Warnings)
	}
	res = mustNormalize(t, "vless://"+testUUID+"@n.example.com:443?security=none&allowInsecure=1#N")
	node = proxyByName(t, res.Content, "N")
	assertNoField(t, node, "skip-cert-verify")
	if !containsWarning(res.Warnings, "未启用 TLS") {
		t.Errorf("none allowInsecure 应提示忽略: %v", res.Warnings)
	}

	// 错误表。
	errCases := []struct {
		name string
		uri  string
		want string
	}{
		{"缺 uuid", "vless://node.example.com:443?security=tls#x", "缺少 uuid"},
		{"缺 host", "vless://" + testUUID + "@:443?security=tls#x", "host 无效"},
		{"缺 port", "vless://" + testUUID + "@node.example.com?security=tls#x", "port 无效"},
		{"security 不支持", "vless://" + testUUID + "@node.example.com:443?security=xtls#x", "security 字段不受支持"},
		{"network 不支持", "vless://" + testUUID + "@node.example.com:443?security=tls&type=kcp#x", "type/network 字段不受支持"},
		{"headerType 不支持", "vless://" + testUUID + "@node.example.com:443?security=tls&type=tcp&headerType=http#x", "headerType 字段不受支持"},
		{"encryption 不支持", "vless://" + testUUID + "@node.example.com:443?security=tls&encryption=aes#x", "encryption 字段不受支持"},
		{"reality 缺 pbk", "vless://" + testUUID + "@node.example.com:443?security=reality&sni=www.example.com#x", "缺少 pbk"},
		{"allowInsecure 非法", "vless://" + testUUID + "@node.example.com:443?security=tls&sni=example.com&allowInsecure=maybe#x", "allowInsecure 字段无效"},
	}
	for _, c := range errCases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Normalize([]byte(c.uri))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err=%v，期望包含 %q", err, c.want)
			}
			if strings.Contains(err.Error(), testUUID) || strings.Contains(err.Error(), testPBK) {
				t.Errorf("错误泄漏凭据: %v", err)
			}
		})
	}
}

func TestVMessProtocol(t *testing.T) {
	base := map[string]any{
		"v":    "2",
		"ps":   "VMess WS",
		"add":  "vm.example.com",
		"port": "443",
		"id":   testUUID,
		"aid":  "0",
		"scy":  "auto",
		"net":  "ws",
		"type": "none",
		"host": "cdn.example.com",
		"path": "/ws",
		"tls":  "tls",
		"sni":  "vm.example.com",
		"alpn": "h2,http/1.1",
		"fp":   "chrome",
	}
	res := mustNormalize(t, vmessURI(t, base))
	node := proxyByName(t, res.Content, "VMess WS")
	assertField(t, node, "type", "vmess")
	assertField(t, node, "server", "vm.example.com")
	assertField(t, node, "port", 443)
	assertField(t, node, "uuid", testUUID)
	assertField(t, node, "alterId", 0)
	assertField(t, node, "cipher", "auto")
	assertField(t, node, "udp", true)
	assertField(t, node, "tls", true)
	assertField(t, node, "servername", "vm.example.com")
	assertField(t, node, "network", "ws")
	assertField(t, node, "ws-opts", map[string]any{"path": "/ws", "headers": map[string]any{"Host": "cdn.example.com"}})
	assertField(t, node, "client-fingerprint", "chrome")
	assertField(t, node, "alpn", []any{"h2", "http/1.1"})
	if len(res.Warnings) != 0 {
		t.Errorf("正常 vmess 不应有警告: %v", res.Warnings)
	}

	// 数字型 port/aid + grpc（path 作为 serviceName）+ 缺省名称回退 fragment。
	grpc := map[string]any{
		"add": "grpc.example.com", "port": 443, "id": testUUID, "aid": 0,
		"scy": "chacha20-poly1305", "net": "grpc", "path": "/svc", "tls": "tls", "sni": "grpc.example.com",
	}
	uri := vmessURI(t, grpc) + "#GRPC%20VMess"
	res = mustNormalize(t, uri)
	node = proxyByName(t, res.Content, "GRPC VMess")
	assertField(t, node, "network", "grpc")
	assertField(t, node, "grpc-opts", map[string]any{"grpc-service-name": "svc"})
	assertField(t, node, "cipher", "chacha20-poly1305")
	assertField(t, node, "servername", "grpc.example.com")

	// h2 + 未知字段 + allowInsecure。
	h2 := map[string]any{
		"ps": "VMess H2", "add": "h2.example.com", "port": "443", "id": testUUID,
		"net": "h2", "host": "a.example.com,b.example.com", "path": "/h2", "tls": "tls",
		"sni": "h2.example.com", "allowInsecure": true, "dn": "ignored.example.com",
	}
	res = mustNormalize(t, vmessURI(t, h2))
	node = proxyByName(t, res.Content, "VMess H2")
	assertField(t, node, "network", "h2")
	assertField(t, node, "h2-opts", map[string]any{"path": "/h2", "host": []any{"a.example.com", "b.example.com"}})
	assertField(t, node, "skip-cert-verify", true)
	if !containsWarning(res.Warnings, "忽略未知字段 dn") {
		t.Errorf("缺少未知字段警告: %v", res.Warnings)
	}
	if !containsWarning(res.Warnings, "中间人") {
		t.Errorf("缺少 allowInsecure 警告: %v", res.Warnings)
	}

	// tcp 无 TLS，默认名称生成。
	tcp := map[string]any{"add": "tcp.example.com", "port": "80", "id": testUUID, "net": "tcp"}
	res = mustNormalize(t, vmessURI(t, tcp))
	node = proxyByName(t, res.Content, "vmess-tcp.example.com:80")
	assertNoField(t, node, "tls")
	assertField(t, node, "network", "tcp")

	// 错误表。
	errCases := []struct {
		name string
		uri  string
		want string
	}{
		{"非法 base64", "vmess://not-base64!!!", "载荷不是合法 base64"},
		{"非法 JSON", "vmess://" + base64.StdEncoding.EncodeToString([]byte("not-json")), "JSON 无效"},
		{"缺 add", vmessURI(t, map[string]any{"port": "443", "id": testUUID}), "缺少 add"},
		{"缺 port", vmessURI(t, map[string]any{"add": "example.com", "id": testUUID}), "缺少 port"},
		{"port 越界", vmessURI(t, map[string]any{"add": "example.com", "port": "70000", "id": testUUID}), "port 无效"},
		{"缺 id", vmessURI(t, map[string]any{"add": "example.com", "port": "443"}), "缺少 id"},
		{"net 不支持", vmessURI(t, map[string]any{"add": "example.com", "port": "443", "id": testUUID, "net": "kcp"}), "net 字段不受支持"},
		{"type 不支持", vmessURI(t, map[string]any{"add": "example.com", "port": "443", "id": testUUID, "type": "http"}), "type 字段不受支持"},
		{"tls 不支持", vmessURI(t, map[string]any{"add": "example.com", "port": "443", "id": testUUID, "tls": "xtls"}), "tls 字段不受支持"},
		{"scy 不支持", vmessURI(t, map[string]any{"add": "example.com", "port": "443", "id": testUUID, "scy": "rot13"}), "scy 字段不受支持"},
	}
	for _, c := range errCases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Normalize([]byte(c.uri))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err=%v，期望包含 %q", err, c.want)
			}
			if strings.Contains(err.Error(), testUUID) {
				t.Errorf("错误泄漏 UUID: %v", err)
			}
		})
	}
}

func TestTrojanProtocol(t *testing.T) {
	ws := "trojan://" + url.QueryEscape("p@ss:"+testSecret) + "@tr.example.com:443?security=tls&sni=tr.example.com&type=ws&host=cdn.example.com&path=%2Fws&alpn=h2&fp=chrome&allowInsecure=1#Trojan%20WS"
	res := mustNormalize(t, ws)
	node := proxyByName(t, res.Content, "Trojan WS")
	assertField(t, node, "type", "trojan")
	assertField(t, node, "server", "tr.example.com")
	assertField(t, node, "port", 443)
	assertField(t, node, "password", "p@ss:"+testSecret)
	assertField(t, node, "sni", "tr.example.com")
	assertField(t, node, "network", "ws")
	assertField(t, node, "ws-opts", map[string]any{"path": "/ws", "headers": map[string]any{"Host": "cdn.example.com"}})
	assertField(t, node, "client-fingerprint", "chrome")
	assertField(t, node, "alpn", []any{"h2"})
	assertField(t, node, "skip-cert-verify", true)
	assertField(t, node, "udp", true)
	if !containsWarning(res.Warnings, "中间人") {
		t.Errorf("缺少 allowInsecure 警告: %v", res.Warnings)
	}

	// sni 缺省回退 host；grpc。
	grpc := "trojan://" + testSecret + "@tr.example.com:443?type=grpc&serviceName=tr-svc&host=cdn.example.com#Trojan%20GRPC"
	node = proxyByName(t, mustNormalize(t, grpc).Content, "Trojan GRPC")
	assertField(t, node, "sni", "cdn.example.com")
	assertField(t, node, "grpc-opts", map[string]any{"grpc-service-name": "tr-svc"})

	// reality。
	real := "trojan://" + testSecret + "@tr.example.com:443?security=reality&sni=www.example.com&pbk=" + testPBK + "&sid=aa&fp=chrome#Trojan%20Reality"
	res = mustNormalize(t, real)
	node = proxyByName(t, res.Content, "Trojan Reality")
	assertField(t, node, "reality-opts", map[string]any{"public-key": testPBK, "short-id": "aa"})

	for _, c := range []struct{ uri, want string }{
		{"trojan://tr.example.com:443?security=tls#x", "缺少 password"},
		{"trojan://" + testSecret + "@tr.example.com:443?security=xtls#x", "security 字段不受支持"},
		{"trojan://" + testSecret + "@tr.example.com:443?type=kcp#x", "type/network 字段不受支持"},
	} {
		_, err := Normalize([]byte(c.uri))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err=%v，期望 %q", c.uri, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), testSecret) {
			t.Errorf("错误泄漏密码: %v", err)
		}
	}
}

func TestHysteria2Protocol(t *testing.T) {
	uri := "hysteria2://" + testSecret + "@hy.example.com:443?sni=hy.example.com&alpn=h3&obfs=salamander&obfs-password=obfs-secret&up=10%20Mbps&down=100&insecure=1#HY2"
	res := mustNormalize(t, uri)
	node := proxyByName(t, res.Content, "HY2")
	assertField(t, node, "type", "hysteria2")
	assertField(t, node, "server", "hy.example.com")
	assertField(t, node, "port", 443)
	assertField(t, node, "password", testSecret)
	assertField(t, node, "sni", "hy.example.com")
	assertField(t, node, "alpn", []any{"h3"})
	assertField(t, node, "obfs", "salamander")
	assertField(t, node, "obfs-password", "obfs-secret")
	assertField(t, node, "up", "10 Mbps")
	assertField(t, node, "down", 100)
	assertField(t, node, "skip-cert-verify", true)
	if !containsWarning(res.Warnings, "中间人") {
		t.Errorf("缺少 allowInsecure 警告: %v", res.Warnings)
	}

	// hy2 别名、pinSHA256、user:pass 认证、未知参数。
	alias := "hy2://user:pass@hy.example.com:8443?sni=hy.example.com&pinSHA256=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef&foo=bar#Alias"
	res = mustNormalize(t, alias)
	node = proxyByName(t, res.Content, "Alias")
	assertField(t, node, "type", "hysteria2")
	assertField(t, node, "server", "hy.example.com")
	assertField(t, node, "port", 8443)
	assertField(t, node, "password", "user:pass")
	assertField(t, node, "fingerprint", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if !containsWarning(res.Warnings, "忽略未知参数 foo") {
		t.Errorf("缺少未知参数警告: %v", res.Warnings)
	}

	for _, c := range []struct{ uri, want string }{
		{"hysteria2://hy.example.com:443#x", "缺少 password"},
		{"hysteria2://" + testSecret + "@hy.example.com:0#x", "port 无效"},
	} {
		_, err := Normalize([]byte(c.uri))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err=%v，期望 %q", c.uri, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), testSecret) {
			t.Errorf("错误泄漏密码: %v", err)
		}
	}
	res = mustNormalize(t, "hy2://"+testSecret+"@hy.example.com:443?fast-open=1#Warn")
	if !containsWarning(res.Warnings, "忽略未知参数 fast-open") {
		t.Errorf("缺少未知参数警告: %v", res.Warnings)
	}
}

func TestTuicProtocol(t *testing.T) {
	uri := "tuic://" + testUUID + ":" + testSecret + "@tu.example.com:443?sni=tu.example.com&alpn=h3&congestion_control=bbr&udp_relay_mode=native&disable_sni=1&reduce_rtt=true&allow_insecure=1#TUIC"
	res := mustNormalize(t, uri)
	node := proxyByName(t, res.Content, "TUIC")
	assertField(t, node, "type", "tuic")
	assertField(t, node, "server", "tu.example.com")
	assertField(t, node, "port", 443)
	assertField(t, node, "uuid", testUUID)
	assertField(t, node, "password", testSecret)
	assertField(t, node, "sni", "tu.example.com")
	assertField(t, node, "alpn", []any{"h3"})
	assertField(t, node, "congestion-controller", "bbr")
	assertField(t, node, "udp-relay-mode", "native")
	assertField(t, node, "disable-sni", true)
	assertField(t, node, "reduce-rtt", true)
	assertField(t, node, "skip-cert-verify", true)
	if !containsWarning(res.Warnings, "中间人") {
		t.Errorf("缺少 allowInsecure 警告: %v", res.Warnings)
	}

	// 别名参数与非法布尔值。
	alt := "tuic://" + testUUID + ":" + testSecret + "@tu.example.com:443?congestion-controller=cubic&udp-relay-mode=quic&reduce_rtt=maybe#Alt"
	if _, err := Normalize([]byte(alt)); err == nil || !strings.Contains(err.Error(), "reduce_rtt 字段无效") {
		t.Errorf("reduce_rtt 非法应报错，得到 %v", err)
	}
	for _, c := range []struct{ uri, want string }{
		{"tuic://" + testUUID + "@tu.example.com:443#x", "缺少 password"},
		{"tuic://:" + testSecret + "@tu.example.com:443#x", "缺少 uuid"},
		{"tuic://" + testUUID + ":" + testSecret + "@tu.example.com:70000#x", "port 无效"},
	} {
		_, err := Normalize([]byte(c.uri))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err=%v，期望 %q", c.uri, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), testSecret) {
			t.Errorf("错误泄漏密码: %v", err)
		}
	}
}

func TestSocks5AndUnsupported(t *testing.T) {
	res := mustNormalize(t, "socks5://user:pass@127.0.0.1:1080#SOCKS")
	node := proxyByName(t, res.Content, "SOCKS")
	assertField(t, node, "type", "socks5")
	assertField(t, node, "server", "127.0.0.1")
	assertField(t, node, "port", 1080)
	assertField(t, node, "username", "user")
	assertField(t, node, "password", "pass")
	assertField(t, node, "udp", true)

	res = mustNormalize(t, "socks5://127.0.0.1:1080#NoAuth")
	node = proxyByName(t, res.Content, "NoAuth")
	assertNoField(t, node, "username")
	assertNoField(t, node, "password")
	assertField(t, node, "udp", true)

	// 不支持协议只报 scheme，不回显其余部分。
	_, err := Normalize([]byte("https://user:" + testSecret + "@example.com/path?token=" + testSecret + "#x"))
	if err == nil || !strings.Contains(err.Error(), "不支持的协议 \"https\"") {
		t.Fatalf("期望 https 协议不支持，得到 %v", err)
	}
	if strings.Contains(err.Error(), testSecret) || strings.Contains(err.Error(), "example.com") || strings.Contains(err.Error(), "token") {
		t.Errorf("未知协议错误泄漏了 URI 内容: %v", err)
	}
}
