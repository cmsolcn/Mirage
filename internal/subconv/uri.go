package subconv

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// supportedSchemes 是支持转换的节点 URI scheme。
var supportedSchemes = map[string]bool{
	"ss":        true,
	"vless":     true,
	"vmess":     true,
	"trojan":    true,
	"hysteria2": true,
	"hy2":       true,
	"tuic":      true,
	"socks5":    true,
	"socks":     true,
}

// nodeError 是节点解析错误：只携带行号、协议与字段名，绝不携带原值。
type nodeError struct {
	line   int
	proto  string
	msg    string
	scheme string
}

func (e *nodeError) Error() string {
	if e.scheme != "" {
		if e.line > 0 {
			return fmt.Sprintf("第 %d 行：不支持的协议 %q", e.line, e.scheme)
		}
		return fmt.Sprintf("不支持的协议 %q", e.scheme)
	}
	if e.line > 0 {
		if e.proto == "" {
			return fmt.Sprintf("第 %d 行：%s", e.line, e.msg)
		}
		return fmt.Sprintf("第 %d 行 %s：%s", e.line, e.proto, e.msg)
	}
	if e.proto == "" {
		return e.msg
	}
	return fmt.Sprintf("%s：%s", e.proto, e.msg)
}

func fieldErr(line int, proto, msg string) error {
	return &nodeError{line: line, proto: proto, msg: msg}
}

func schemeErr(line int, scheme string) error {
	return &nodeError{line: line, scheme: scheme}
}

func warnf(line int, proto, format string, args ...any) string {
	msg := fmt.Sprintf(format, args...)
	if line > 0 {
		return fmt.Sprintf("第 %d 行 %s：%s", line, proto, msg)
	}
	return fmt.Sprintf("%s：%s", proto, msg)
}

// uriScheme 提取 "scheme://" 中的 scheme（小写），不依赖 url.Parse，避免对
// legacy ss:// 等非标准授权部分产生误判。
func uriScheme(raw string) (string, bool) {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return "", false
	}
	scheme := raw[:idx]
	for i, r := range scheme {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case i > 0 && (r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.'):
		default:
			return "", false
		}
	}
	return strings.ToLower(scheme), true
}

// splitURI 把节点 URI 拆成 scheme、主体、query 与 fragment。
func splitURI(raw string) (scheme, body, queryRaw, fragmentRaw string, err error) {
	scheme, ok := uriScheme(raw)
	if !ok {
		return "", "", "", "", errors.New("not uri")
	}
	rest := raw[strings.Index(raw, "://")+3:]
	if i := strings.IndexByte(rest, '#'); i >= 0 {
		fragmentRaw = rest[i+1:]
		rest = rest[:i]
	}
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		queryRaw = rest[i+1:]
		rest = rest[:i]
	}
	return scheme, rest, queryRaw, fragmentRaw, nil
}

// parseSingleNode 解析一条节点 URI 并生成 mihomo proxy 映射。
func parseSingleNode(raw string, line int, used map[string]bool) (map[string]any, []string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return nil, nil, &nodeError{line: line, msg: "不是节点 URI"}
	}
	scheme, body, queryRaw, fragmentRaw, err := splitURI(raw)
	if err != nil {
		return nil, nil, &nodeError{line: line, msg: "不是节点 URI"}
	}
	if !supportedSchemes[scheme] {
		return nil, nil, schemeErr(line, scheme)
	}
	fragmentHint := decodeFragment(fragmentRaw)

	var (
		node     map[string]any
		nameHint string
		warns    []string
	)
	switch scheme {
	case "ss":
		node, nameHint, warns, err = buildSS(line, body, queryRaw, fragmentHint)
	case "vless":
		node, nameHint, warns, err = buildVless(line, body, queryRaw, fragmentHint)
	case "vmess":
		node, nameHint, warns, err = buildVmess(line, body, queryRaw, fragmentHint)
	case "trojan":
		node, nameHint, warns, err = buildTrojan(line, body, queryRaw, fragmentHint)
	case "hysteria2", "hy2":
		node, nameHint, warns, err = buildHysteria2(line, body, queryRaw, fragmentHint)
	case "tuic":
		node, nameHint, warns, err = buildTuic(line, body, queryRaw, fragmentHint)
	case "socks5", "socks":
		node, nameHint, warns, err = buildSocks5(line, body, queryRaw, fragmentHint)
	}
	if err != nil {
		return nil, nil, err
	}
	if len(warns) > 0 {
		// 删除空警告；保持顺序。
		kept := warns[:0]
		for _, w := range warns {
			if w != "" {
				kept = append(kept, w)
			}
		}
		warns = kept
	}
	if strings.TrimSpace(nameHint) == "" {
		nameHint = generatedName(node)
	}
	node["name"] = uniqueName(nameHint, used)
	return node, warns, nil
}

// decodeFragment 对 fragment 做 URL 解码；非法转义时回退原文，避免因名称丢弃节点。
func decodeFragment(raw string) string {
	if raw == "" {
		return ""
	}
	if s, err := url.PathUnescape(raw); err == nil {
		return s
	}
	return raw
}

// generatedName 为空名称生成确定性名称：<proto>-<server>:<port>。
func generatedName(node map[string]any) string {
	proto, _ := node["type"].(string)
	server, _ := node["server"].(string)
	port, _ := node["port"].(int)
	if server == "" {
		return proto
	}
	host := server
	if strings.Contains(server, ":") {
		host = "[" + server + "]"
	}
	if port > 0 {
		return fmt.Sprintf("%s-%s:%d", proto, host, port)
	}
	return proto + "-" + host
}

// parseQuery 解析 URI query，键统一小写；同键取第一个值，容忍值中的分号。
func parseQuery(raw string) (map[string]string, error) {
	q := make(map[string]string)
	if raw == "" {
		return q, nil
	}
	for _, part := range strings.Split(raw, "&") {
		if part == "" {
			continue
		}
		key, val, _ := strings.Cut(part, "=")
		kd, err := url.QueryUnescape(key)
		if err != nil {
			return nil, err
		}
		vd, err := url.QueryUnescape(val)
		if err != nil {
			return nil, err
		}
		kd = strings.ToLower(strings.TrimSpace(kd))
		if kd == "" {
			continue
		}
		if _, exists := q[kd]; !exists {
			q[kd] = vd
		}
	}
	return q, nil
}

// splitUserinfo 以最后一个 @ 拆分 userinfo 与 hostport。
func splitUserinfo(body string) (userinfo, hostport string, has bool) {
	if i := strings.LastIndexByte(body, '@'); i >= 0 {
		return body[:i], body[i+1:], true
	}
	return "", body, false
}

var (
	errBadHost = errors.New("bad host")
	errBadPort = errors.New("bad port")
)

// parseHostPort 解析 host:port（支持 [IPv6]:port 与域名/IPv4）。
func parseHostPort(hostport string) (string, int, error) {
	if hostport == "" {
		return "", 0, errBadHost
	}
	var host, portStr string
	if strings.HasPrefix(hostport, "[") {
		end := strings.IndexByte(hostport, ']')
		if end < 0 {
			return "", 0, errBadHost
		}
		host = hostport[1:end]
		rest := hostport[end+1:]
		if !strings.HasPrefix(rest, ":") {
			return "", 0, errBadPort
		}
		portStr = rest[1:]
	} else {
		idx := strings.LastIndexByte(hostport, ':')
		if idx < 0 {
			return "", 0, errBadPort
		}
		host = hostport[:idx]
		portStr = hostport[idx+1:]
	}
	if !validHost(host) {
		return "", 0, errBadHost
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, errBadPort
	}
	return host, port, nil
}

// validHost 校验主机：非空、无空白/控制字符/路径分隔符；含冒号时必须是合法 IPv6。
func validHost(host string) bool {
	if host == "" || strings.ContainsAny(host, " \t\r\n/\\?#@") {
		return false
	}
	for _, r := range host {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	if strings.Contains(host, ":") {
		return net.ParseIP(host) != nil
	}
	return true
}

// validUUID 校验标准 UUID（8-4-4-4-12，或 32 位十六进制）格式。
func validUUID(v string) bool {
	v = strings.TrimSpace(v)
	switch len(v) {
	case 36:
		for i, r := range v {
			switch i {
			case 8, 13, 18, 23:
				if r != '-' {
					return false
				}
			default:
				if !isHexRune(r) {
					return false
				}
			}
		}
		return true
	case 32:
		for _, r := range v {
			if !isHexRune(r) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func isHexRune(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

// validToken 校验密码/标识类字符串：非空、无空白/控制字符与路径分隔符。
func validToken(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	for _, r := range v {
		if r <= 0x20 || r == 0x7f || r == ':' || r == '/' || r == '?' || r == '#' || r == '@' {
			return false
		}
	}
	return true
}

func mapHostPortErr(line int, proto string, err error) error {
	if errors.Is(err, errBadHost) {
		return fieldErr(line, proto, "host 无效")
	}
	return fieldErr(line, proto, "port 无效")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func defaultString(v, def string) string {
	if t := strings.TrimSpace(v); t != "" {
		return t
	}
	return def
}

// splitList 拆分逗号分隔列表（去空白、去空项）。
func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func firstHost(raw string) string {
	hosts := splitList(raw)
	if len(hosts) > 0 {
		return hosts[0]
	}
	return ""
}

// setList 把列表放入 node[key]（空列表不写入）。
func setList(node map[string]any, key, raw string) {
	if list := splitList(raw); len(list) > 0 {
		node[key] = list
	}
}

// boolValue 解析 allowInsecure 一类布尔参数。
func boolValue(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off", "":
		return false, true
	default:
		return false, false
	}
}

// queryBool 按顺序查找布尔查询参数；present 表示出现，valid 表示取值合法。
func queryBool(q map[string]string, names ...string) (val, present, valid bool) {
	for _, name := range names {
		if raw, ok := q[name]; ok {
			v, ok2 := boolValue(raw)
			return v, true, ok2
		}
	}
	return false, false, true
}

// insecureWarnings 应用 allowInsecure/insecure/skip-cert-verify：
//   - tls：映射为 skip-cert-verify: true，并警告跳过证书校验的安全边界；
//   - reality：REALITY 不使用 CA 校验，忽略并提示；
//   - none：未启用 TLS，忽略并提示。
func insecureWarnings(line int, proto, mode string, q map[string]string, node map[string]any) ([]string, error) {
	val, present, valid := queryBool(q, "allowinsecure", "allow_insecure", "insecure", "skip-cert-verify")
	if !present {
		return nil, nil
	}
	if !valid {
		return nil, fieldErr(line, proto, "allowInsecure 字段无效")
	}
	if !val {
		return nil, nil
	}
	switch mode {
	case "tls":
		node["skip-cert-verify"] = true
		return []string{warnf(line, proto, "allowInsecure 已映射为 skip-cert-verify: true（跳过 TLS 证书校验，存在中间人风险）")}, nil
	case "reality":
		return []string{warnf(line, proto, "reality 模式不使用 allowInsecure，已忽略")}, nil
	default:
		return []string{warnf(line, proto, "未启用 TLS，已忽略 allowInsecure")}, nil
	}
}

func normalizeNetwork(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "tcp", "raw":
		return "tcp", true
	case "ws", "websocket":
		return "ws", true
	case "grpc":
		return "grpc", true
	case "http":
		return "http", true
	case "h2":
		return "h2", true
	default:
		return "", false
	}
}

func wsOpts(host, path string) map[string]any {
	opts := map[string]any{"path": defaultString(path, "/")}
	if h := firstHost(host); h != "" {
		opts["headers"] = map[string]any{"Host": h}
	}
	return opts
}

func httpOpts(host, path string) map[string]any {
	opts := map[string]any{
		"method": "GET",
		"path":   []string{defaultString(path, "/")},
	}
	if hosts := splitList(host); len(hosts) > 0 {
		opts["headers"] = map[string]any{"Host": hosts}
	}
	return opts
}

func h2Opts(host, path string) map[string]any {
	opts := map[string]any{"path": defaultString(path, "/")}
	if hosts := splitList(host); len(hosts) > 0 {
		opts["host"] = hosts
	}
	return opts
}

func grpcOpts(service string) map[string]any {
	svc := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(service), "/"))
	if svc == "" {
		return nil
	}
	return map[string]any{"grpc-service-name": svc}
}

// applyTransport 写入 network 及对应传输层 opts。
func applyTransport(node map[string]any, network, host, path, service string) {
	node["network"] = network
	switch network {
	case "ws":
		node["ws-opts"] = wsOpts(host, path)
	case "grpc":
		svc := service
		if svc == "" {
			svc = path
		}
		if opts := grpcOpts(svc); opts != nil {
			node["grpc-opts"] = opts
		}
	case "http":
		node["http-opts"] = httpOpts(host, path)
	case "h2":
		node["h2-opts"] = h2Opts(host, path)
	}
}

// setReality 写入 reality-opts；spx 映射为 spider-x 并提示当前 mihomo 版本可能忽略。
func setReality(line int, proto string, q map[string]string, node map[string]any) ([]string, error) {
	pbk := firstNonEmpty(q["pbk"], q["publickey"])
	if pbk == "" {
		return nil, fieldErr(line, proto, "缺少 pbk")
	}
	reality := map[string]any{"public-key": pbk}
	if sid := firstNonEmpty(q["sid"], q["shortid"]); sid != "" {
		reality["short-id"] = sid
	}
	var warns []string
	if spx := firstNonEmpty(q["spx"], q["spiderx"]); spx != "" {
		reality["spider-x"] = spx
		warns = append(warns, warnf(line, proto, "spx 已映射为 reality-opts.spider-x（当前 mihomo 版本可能忽略该字段）"))
	}
	node["reality-opts"] = reality
	return warns, nil
}

// setFingerprint 写入 client-fingerprint（fp/fingerprint）。
func setFingerprint(node map[string]any, q map[string]string) {
	if fp := firstNonEmpty(q["fp"], q["fingerprint"]); fp != "" {
		node["client-fingerprint"] = fp
	}
}

// decodeBase64Component 解码单个 base64 片段（method:password、vmess JSON 等），
// 容忍 URL-safe 与缺失 padding。
func decodeBase64Component(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch >= 'A' && ch <= 'Z', ch >= 'a' && ch <= 'z', ch >= '0' && ch <= '9', ch == '+', ch == '/', ch == '=':
			b.WriteByte(ch)
		case ch == '-':
			b.WriteByte('+')
		case ch == '_':
			b.WriteByte('/')
		default:
			return "", false
		}
	}
	text := strings.TrimRight(b.String(), "=")
	if text == "" || strings.Contains(text, "=") {
		return "", false
	}
	switch len(text) % 4 {
	case 1:
		return "", false
	case 2:
		text += "=="
	case 3:
		text += "="
	}
	decoded, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(decoded) == 0 {
		return "", false
	}
	return string(decoded), true
}

// ---- ss ----

func buildSS(line int, body, queryRaw, fragmentHint string) (map[string]any, string, []string, error) {
	const proto = "ss"
	q, err := parseQuery(queryRaw)
	if err != nil {
		return nil, "", nil, fieldErr(line, proto, "query 字段无效")
	}
	body = strings.TrimSuffix(strings.TrimSpace(body), "/")
	var (
		method, password, host string
		port                   int
	)
	if strings.Contains(body, "@") {
		userinfo, hostport, _ := splitUserinfo(body)
		if userinfo == "" {
			return nil, "", nil, fieldErr(line, proto, "缺少 userinfo")
		}
		decoded, ok := decodeSSUserinfo(userinfo)
		if !ok {
			return nil, "", nil, fieldErr(line, proto, "userinfo 字段无效")
		}
		m, p, has := strings.Cut(decoded, ":")
		if !has || m == "" || p == "" {
			return nil, "", nil, fieldErr(line, proto, "userinfo 字段无效")
		}
		method, password = m, p
		h, prt, herr := parseHostPort(hostport)
		if herr != nil {
			return nil, "", nil, mapHostPortErr(line, proto, herr)
		}
		host, port = h, prt
	} else {
		decoded, ok := decodeBase64Component(body)
		if !ok {
			return nil, "", nil, fieldErr(line, proto, "userinfo 字段无效")
		}
		at := strings.LastIndexByte(decoded, '@')
		if at < 0 {
			return nil, "", nil, fieldErr(line, proto, "host 无效")
		}
		creds, hostport := decoded[:at], decoded[at+1:]
		m, p, has := strings.Cut(creds, ":")
		if !has || m == "" || p == "" {
			return nil, "", nil, fieldErr(line, proto, "userinfo 字段无效")
		}
		method, password = m, p
		h, prt, herr := parseHostPort(hostport)
		if herr != nil {
			return nil, "", nil, mapHostPortErr(line, proto, herr)
		}
		host, port = h, prt
	}
	if !validToken(method) {
		return nil, "", nil, fieldErr(line, proto, "method 无效")
	}
	if strings.ContainsAny(password, "\r\n") {
		return nil, "", nil, fieldErr(line, proto, "password 无效")
	}
	node := map[string]any{
		"type":     "ss",
		"server":   host,
		"port":     port,
		"cipher":   method,
		"password": password,
		"udp":      true,
	}
	var warns []string
	if pluginRaw, ok := q["plugin"]; ok && strings.TrimSpace(pluginRaw) != "" {
		plugin, pluginOpts, pWarns, perr := parseSSPlugin(line, proto, pluginRaw)
		if perr != nil {
			return nil, "", nil, perr
		}
		node["plugin"] = plugin
		if pluginOpts != nil {
			node["plugin-opts"] = pluginOpts
		}
		warns = append(warns, pWarns...)
	}
	if w := unknownParamsWarning(line, proto, q, map[string]bool{"plugin": true}); w != "" {
		warns = append(warns, w)
	}
	return node, fragmentHint, warns, nil
}

// decodeSSUserinfo 解码 SIP002/明文 userinfo：method:password 或 base64(method:password)。
func decodeSSUserinfo(userinfo string) (string, bool) {
	decoded, uerr := url.PathUnescape(userinfo)
	if uerr == nil && strings.Contains(decoded, ":") {
		return decoded, true
	}
	if raw, ok := decodeBase64Component(userinfo); ok && strings.Contains(raw, ":") {
		return raw, true
	}
	if uerr == nil && decoded != "" {
		return "", false
	}
	return "", false
}

func parseSSPlugin(line int, proto, raw string) (string, map[string]any, []string, error) {
	parts := strings.Split(raw, ";")
	name := strings.ToLower(strings.TrimSpace(parts[0]))
	opts := map[string]string{}
	flags := map[string]bool{}
	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, val, has := strings.Cut(part, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		if has {
			opts[key] = strings.TrimSpace(val)
		} else if key != "" {
			flags[key] = true
		}
	}
	unknown := func(knownOpts, knownFlags map[string]bool) []string {
		var out []string
		for k := range opts {
			if !knownOpts[k] {
				out = append(out, sanitizeParamName(k))
			}
		}
		for k := range flags {
			if !knownFlags[k] {
				out = append(out, sanitizeParamName(k))
			}
		}
		if len(out) == 0 {
			return nil
		}
		sort.Strings(out)
		return out
	}
	pluginWarn := func(unknownKeys []string) []string {
		if len(unknownKeys) == 0 {
			return nil
		}
		return []string{warnf(line, proto, "忽略未知 plugin 参数 %s", strings.Join(unknownKeys, "、"))}
	}

	switch name {
	case "obfs-local", "simple-obfs", "obfs":
		mode := strings.ToLower(firstNonEmpty(opts["obfs"], opts["mode"]))
		if mode != "http" && mode != "tls" {
			return "", nil, nil, fieldErr(line, proto, "plugin 参数无效")
		}
		out := map[string]any{"mode": mode}
		if host := firstNonEmpty(opts["obfs-host"], opts["host"]); host != "" {
			out["host"] = host
		}
		unk := unknown(
			map[string]bool{"obfs": true, "mode": true, "obfs-host": true, "host": true},
			map[string]bool{},
		)
		return "obfs", out, pluginWarn(unk), nil
	case "v2ray-plugin":
		mode := strings.ToLower(firstNonEmpty(opts["mode"], "websocket"))
		if mode != "websocket" {
			return "", nil, nil, fieldErr(line, proto, "plugin 参数无效")
		}
		out := map[string]any{"mode": "websocket"}
		tlsOn := flags["tls"]
		if v, ok := opts["tls"]; ok {
			b, valid := boolValue(v)
			if !valid {
				return "", nil, nil, fieldErr(line, proto, "plugin 参数无效")
			}
			tlsOn = b
		}
		if tlsOn {
			out["tls"] = true
		}
		if host := firstNonEmpty(opts["host"], opts["hostname"]); host != "" {
			out["host"] = host
		}
		if path := opts["path"]; path != "" {
			out["path"] = path
		}
		muxOn := flags["mux"]
		if v, ok := opts["mux"]; ok {
			b, valid := boolValue(v)
			if !valid {
				return "", nil, nil, fieldErr(line, proto, "plugin 参数无效")
			}
			muxOn = b
		}
		if muxOn {
			out["mux"] = true
		}
		unk := unknown(
			map[string]bool{"mode": true, "tls": true, "host": true, "hostname": true, "path": true, "mux": true},
			map[string]bool{"tls": true, "mux": true},
		)
		return "v2ray-plugin", out, pluginWarn(unk), nil
	default:
		return "", nil, nil, fieldErr(line, proto, "plugin 不受支持")
	}
}

// ---- vless ----

var vlessKnown = setOf(
	"encryption", "security", "type", "network", "flow", "sni", "peer", "fp", "fingerprint",
	"pbk", "publickey", "sid", "shortid", "spx", "spiderx", "headertype", "host", "path",
	"servicename", "mode", "alpn", "allowinsecure", "allow_insecure", "insecure",
	"skip-cert-verify", "packetencoding", "packet-encoding",
)

func buildVless(line int, body, queryRaw, fragmentHint string) (map[string]any, string, []string, error) {
	const proto = "vless"
	q, err := parseQuery(queryRaw)
	if err != nil {
		return nil, "", nil, fieldErr(line, proto, "query 字段无效")
	}
	userinfo, hostport, has := splitUserinfo(strings.TrimSuffix(strings.TrimSpace(body), "/"))
	if !has || userinfo == "" {
		return nil, "", nil, fieldErr(line, proto, "缺少 uuid")
	}
	uuidVal, uerr := url.PathUnescape(userinfo)
	if uerr != nil || !validUUID(uuidVal) {
		return nil, "", nil, fieldErr(line, proto, "uuid 无效")
	}
	host, port, herr := parseHostPort(hostport)
	if herr != nil {
		return nil, "", nil, mapHostPortErr(line, proto, herr)
	}
	if enc := strings.ToLower(strings.TrimSpace(q["encryption"])); enc != "" && enc != "none" {
		return nil, "", nil, fieldErr(line, proto, "encryption 字段不受支持")
	}
	security := strings.ToLower(strings.TrimSpace(firstNonEmpty(q["security"], "none")))
	if security != "none" && security != "tls" && security != "reality" {
		return nil, "", nil, fieldErr(line, proto, "security 字段不受支持")
	}
	netRaw := firstNonEmpty(q["type"], q["network"], "tcp")
	network, ok := normalizeNetwork(netRaw)
	if !ok {
		return nil, "", nil, fieldErr(line, proto, "type/network 字段不受支持")
	}
	if ht := strings.ToLower(strings.TrimSpace(q["headertype"])); ht != "" && ht != "none" {
		return nil, "", nil, fieldErr(line, proto, "headerType 字段不受支持")
	}

	node := map[string]any{
		"type":   "vless",
		"server": host,
		"port":   port,
		"uuid":   uuidVal,
		"udp":    true,
	}
	var warns []string
	if flow := firstNonEmpty(q["flow"]); flow != "" {
		node["flow"] = flow
	}
	hostParam := q["host"]
	pathParam := q["path"]
	service := q["servicename"]
	if sni := firstNonEmpty(q["sni"], q["peer"]); sni != "" && security != "none" {
		node["servername"] = sni
	} else if security != "none" {
		fallback := ""
		if h := firstHost(hostParam); h != "" {
			fallback = h
		} else if security == "reality" {
			fallback = host
		}
		if fallback != "" {
			node["servername"] = fallback
		}
	}
	setFingerprint(node, q)
	setList(node, "alpn", q["alpn"])
	if pe := strings.ToLower(strings.TrimSpace(firstNonEmpty(q["packetencoding"], q["packet-encoding"]))); pe != "" {
		if pe == "xudp" || pe == "packetaddr" {
			node["packet-encoding"] = pe
		} else {
			warns = append(warns, warnf(line, proto, "packetEncoding 字段不受支持，已忽略"))
		}
	}
	applyTransport(node, network, hostParam, pathParam, service)
	if network == "grpc" {
		if mode := strings.ToLower(strings.TrimSpace(q["mode"])); mode != "" && mode != "gun" {
			warns = append(warns, warnf(line, proto, "grpc mode 字段不受支持，已忽略"))
		}
	}
	switch security {
	case "tls":
		node["tls"] = true
	case "reality":
		node["tls"] = true
		rw, rerr := setReality(line, proto, q, node)
		if rerr != nil {
			return nil, "", nil, rerr
		}
		warns = append(warns, rw...)
		if _, ok := node["client-fingerprint"]; !ok {
			warns = append(warns, warnf(line, proto, "reality 缺少 fp 字段（mihomo 将使用默认指纹）"))
		}
	}
	iw, ierr := insecureWarnings(line, proto, security, q, node)
	if ierr != nil {
		return nil, "", nil, ierr
	}
	warns = append(warns, iw...)
	if w := unknownParamsWarning(line, proto, q, vlessKnown); w != "" {
		warns = append(warns, w)
	}
	return node, fragmentHint, warns, nil
}

// ---- vmess ----

var vmessKnown = setOf(
	"v", "ps", "add", "port", "id", "aid", "scy", "net", "type", "host", "path",
	"tls", "sni", "alpn", "fp", "allowInsecure", "allowinsecure", "allow_insecure", "skip-cert-verify",
)

func buildVmess(line int, body, queryRaw, fragmentHint string) (map[string]any, string, []string, error) {
	const proto = "vmess"
	trimmed := strings.TrimSpace(body)
	var payload []byte
	if strings.HasPrefix(trimmed, "{") {
		payload = []byte(trimmed)
	} else {
		decoded, ok := decodeBase64Component(trimmed)
		if !ok {
			return nil, "", nil, fieldErr(line, proto, "载荷不是合法 base64")
		}
		payload = []byte(decoded)
	}
	payload = bytes.TrimPrefix(payload, utf8BOM)
	if !strings.HasPrefix(strings.TrimSpace(string(payload)), "{") {
		return nil, "", nil, fieldErr(line, proto, "JSON 无效")
	}
	var obj map[string]any
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, "", nil, fieldErr(line, proto, "JSON 无效")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, "", nil, fieldErr(line, proto, "JSON 无效")
	}

	var warns []string
	field := func(key string) (string, bool) {
		raw, ok := obj[key]
		if !ok || raw == nil {
			return "", true
		}
		switch v := raw.(type) {
		case string:
			return v, true
		case json.Number:
			return v.String(), true
		case bool:
			if v {
				return "true", true
			}
			return "false", true
		default:
			return "", false
		}
	}
	add, ok := field("add")
	if !ok || !validHost(strings.TrimSpace(add)) {
		if strings.TrimSpace(add) == "" {
			return nil, "", nil, fieldErr(line, proto, "缺少 add")
		}
		return nil, "", nil, fieldErr(line, proto, "add 无效")
	}
	add = strings.TrimSpace(add)
	portStr, ok := field("port")
	if !ok || strings.TrimSpace(portStr) == "" {
		return nil, "", nil, fieldErr(line, proto, "缺少 port")
	}
	port, perr := strconv.Atoi(strings.TrimSpace(portStr))
	if perr != nil || port < 1 || port > 65535 {
		return nil, "", nil, fieldErr(line, proto, "port 无效")
	}
	id, ok := field("id")
	if !ok || strings.TrimSpace(id) == "" {
		return nil, "", nil, fieldErr(line, proto, "缺少 id")
	}
	if !validToken(id) {
		return nil, "", nil, fieldErr(line, proto, "id 无效")
	}
	aid := 0
	if raw, exists := obj["aid"]; exists && raw != nil {
		aidStr, ok := field("aid")
		if !ok {
			return nil, "", nil, fieldErr(line, proto, "aid 无效")
		}
		if strings.TrimSpace(aidStr) != "" {
			n, err := strconv.Atoi(strings.TrimSpace(aidStr))
			if err != nil || n < 0 || n > 65535 {
				return nil, "", nil, fieldErr(line, proto, "aid 无效")
			}
			aid = n
		}
	}
	scy := strings.ToLower(strings.TrimSpace(firstNonEmpty(mustField(field, "scy"), "auto")))
	switch scy {
	case "auto", "aes-128-gcm", "chacha20-poly1305", "none", "zero":
	default:
		return nil, "", nil, fieldErr(line, proto, "scy 字段不受支持")
	}
	netRaw := firstNonEmpty(mustField(field, "net"), "tcp")
	network, ok := normalizeNetwork(netRaw)
	if !ok {
		return nil, "", nil, fieldErr(line, proto, "net 字段不受支持")
	}
	headerType := strings.ToLower(strings.TrimSpace(mustField(field, "type")))
	if headerType != "" && headerType != "none" {
		return nil, "", nil, fieldErr(line, proto, "type 字段不受支持")
	}
	tlsRaw := strings.ToLower(strings.TrimSpace(mustField(field, "tls")))
	tlsOn := false
	switch tlsRaw {
	case "", "none", "false", "0":
	case "tls", "true", "1":
		tlsOn = true
	default:
		return nil, "", nil, fieldErr(line, proto, "tls 字段不受支持")
	}
	hostParam := mustField(field, "host")
	pathParam := mustField(field, "path")
	sni := mustField(field, "sni")
	alpnRaw := mustField(field, "alpn")
	fp := strings.TrimSpace(firstNonEmpty(mustField(field, "fp")))
	ps := strings.TrimSpace(mustField(field, "ps"))
	nameHint := ps
	if nameHint == "" {
		nameHint = fragmentHint
	}

	node := map[string]any{
		"type":    "vmess",
		"server":  add,
		"port":    port,
		"uuid":    id,
		"alterId": aid,
		"cipher":  scy,
		"udp":     true,
	}
	if tlsOn {
		node["tls"] = true
		if sni == "" {
			sni = firstHost(hostParam)
		}
		if sni != "" {
			node["servername"] = sni
		}
	}
	if fp != "" {
		node["client-fingerprint"] = fp
	}
	setList(node, "alpn", alpnRaw)
	applyTransport(node, network, hostParam, pathParam, "")
	// allowInsecure（非标准扩展，兼容部分生成器）
	if val, present, valid := vmessInsecure(obj); present {
		if !valid {
			return nil, "", nil, fieldErr(line, proto, "allowInsecure 字段无效")
		}
		if val {
			switch {
			case tlsOn:
				node["skip-cert-verify"] = true
				warns = append(warns, warnf(line, proto, "allowInsecure 已映射为 skip-cert-verify: true（跳过 TLS 证书校验，存在中间人风险）"))
			default:
				warns = append(warns, warnf(line, proto, "未启用 TLS，已忽略 allowInsecure"))
			}
		}
	}
	var unknown []string
	for key := range obj {
		if !vmessKnown[key] {
			unknown = append(unknown, sanitizeParamName(key))
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		warns = append(warns, warnf(line, proto, "忽略未知字段 %s", strings.Join(unknown, "、")))
	}
	if strings.TrimSpace(queryRaw) != "" {
		if q, qerr := parseQuery(queryRaw); qerr == nil {
			if w := unknownParamsWarning(line, proto, q, map[string]bool{}); w != "" {
				warns = append(warns, w)
			}
		}
	}
	return node, nameHint, warns, nil
}

func mustField(field func(string) (string, bool), key string) string {
	v, _ := field(key)
	return v
}

// vmessInsecure 解析 vmess JSON 中非标准的 allowInsecure/skip-cert-verify 字段。
func vmessInsecure(obj map[string]any) (val, present, valid bool) {
	for _, key := range []string{"allowInsecure", "allow_insecure", "skip-cert-verify"} {
		raw, ok := obj[key]
		if !ok || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case bool:
			return v, true, true
		case string:
			b, ok := boolValue(v)
			return b, true, ok
		case json.Number:
			b, ok := boolValue(v.String())
			return b, true, ok
		default:
			return false, true, false
		}
	}
	return false, false, true
}

// ---- trojan ----

var trojanKnown = setOf(
	"security", "type", "network", "sni", "peer", "fp", "fingerprint", "host", "path",
	"servicename", "mode", "alpn", "allowinsecure", "allow_insecure", "insecure",
	"skip-cert-verify", "flow", "pbk", "publickey", "sid", "shortid", "spx", "spiderx",
	"headertype",
)

func buildTrojan(line int, body, queryRaw, fragmentHint string) (map[string]any, string, []string, error) {
	const proto = "trojan"
	q, err := parseQuery(queryRaw)
	if err != nil {
		return nil, "", nil, fieldErr(line, proto, "query 字段无效")
	}
	userinfo, hostport, has := splitUserinfo(strings.TrimSuffix(strings.TrimSpace(body), "/"))
	if !has || userinfo == "" {
		return nil, "", nil, fieldErr(line, proto, "缺少 password")
	}
	password, uerr := url.PathUnescape(userinfo)
	if uerr != nil || strings.TrimSpace(password) == "" || strings.ContainsAny(password, "\r\n") {
		return nil, "", nil, fieldErr(line, proto, "password 无效")
	}
	host, port, herr := parseHostPort(hostport)
	if herr != nil {
		return nil, "", nil, mapHostPortErr(line, proto, herr)
	}
	security := strings.ToLower(strings.TrimSpace(firstNonEmpty(q["security"], "tls")))
	if security != "tls" && security != "reality" {
		return nil, "", nil, fieldErr(line, proto, "security 字段不受支持")
	}
	netRaw := firstNonEmpty(q["type"], q["network"], "tcp")
	network, ok := normalizeNetwork(netRaw)
	if !ok {
		return nil, "", nil, fieldErr(line, proto, "type/network 字段不受支持")
	}
	if ht := strings.ToLower(strings.TrimSpace(q["headertype"])); ht != "" && ht != "none" {
		return nil, "", nil, fieldErr(line, proto, "headerType 字段不受支持")
	}
	node := map[string]any{
		"type":     "trojan",
		"server":   host,
		"port":     port,
		"password": password,
		"udp":      true,
	}
	var warns []string
	hostParam := q["host"]
	pathParam := q["path"]
	service := q["servicename"]
	if sni := firstNonEmpty(q["sni"], q["peer"]); sni != "" {
		node["sni"] = sni
	} else if h := firstHost(hostParam); h != "" {
		node["sni"] = h
	}
	setFingerprint(node, q)
	setList(node, "alpn", q["alpn"])
	if flow := firstNonEmpty(q["flow"]); flow != "" {
		node["flow"] = flow
	}
	applyTransport(node, network, hostParam, pathParam, service)
	if network == "grpc" {
		if mode := strings.ToLower(strings.TrimSpace(q["mode"])); mode != "" && mode != "gun" {
			warns = append(warns, warnf(line, proto, "grpc mode 字段不受支持，已忽略"))
		}
	}
	if security == "reality" {
		rw, rerr := setReality(line, proto, q, node)
		if rerr != nil {
			return nil, "", nil, rerr
		}
		warns = append(warns, rw...)
		if _, ok := node["client-fingerprint"]; !ok {
			warns = append(warns, warnf(line, proto, "reality 缺少 fp 字段（mihomo 将使用默认指纹）"))
		}
	}
	iw, ierr := insecureWarnings(line, proto, security, q, node)
	if ierr != nil {
		return nil, "", nil, ierr
	}
	warns = append(warns, iw...)
	if w := unknownParamsWarning(line, proto, q, trojanKnown); w != "" {
		warns = append(warns, w)
	}
	return node, fragmentHint, warns, nil
}

// ---- hysteria2 / hy2 ----

var hysteria2Known = setOf(
	"sni", "peer", "insecure", "allowinsecure", "allow_insecure", "skip-cert-verify",
	"obfs", "obfs-password", "obfs_password", "up", "down", "alpn", "pinsha256",
	"pin-sha256", "fingerprint",
)

func buildHysteria2(line int, body, queryRaw, fragmentHint string) (map[string]any, string, []string, error) {
	const proto = "hysteria2"
	q, err := parseQuery(queryRaw)
	if err != nil {
		return nil, "", nil, fieldErr(line, proto, "query 字段无效")
	}
	userinfo, hostport, has := splitUserinfo(strings.TrimSuffix(strings.TrimSpace(body), "/"))
	if !has || userinfo == "" {
		return nil, "", nil, fieldErr(line, proto, "缺少 password")
	}
	password, uerr := url.PathUnescape(userinfo)
	if uerr != nil || strings.TrimSpace(password) == "" || strings.ContainsAny(password, "\r\n") {
		return nil, "", nil, fieldErr(line, proto, "password 无效")
	}
	host, port, herr := parseHostPort(hostport)
	if herr != nil {
		return nil, "", nil, mapHostPortErr(line, proto, herr)
	}
	node := map[string]any{
		"type":     "hysteria2",
		"server":   host,
		"port":     port,
		"password": password,
	}
	var warns []string
	if sni := firstNonEmpty(q["sni"], q["peer"]); sni != "" {
		node["sni"] = sni
	}
	setList(node, "alpn", q["alpn"])
	obfs := strings.ToLower(firstNonEmpty(q["obfs"]))
	if obfs != "" && obfs != "none" {
		node["obfs"] = obfs
		if op := firstNonEmpty(q["obfs-password"], q["obfs_password"]); op != "" {
			node["obfs-password"] = op
		}
	} else if firstNonEmpty(q["obfs-password"], q["obfs_password"]) != "" {
		warns = append(warns, warnf(line, proto, "未启用 obfs，已忽略 obfs-password"))
	}
	if up := firstNonEmpty(q["up"]); up != "" {
		node["up"] = bandwidthValue(up)
	}
	if down := firstNonEmpty(q["down"]); down != "" {
		node["down"] = bandwidthValue(down)
	}
	if pin := firstNonEmpty(q["pinsha256"], q["pin-sha256"], q["fingerprint"]); pin != "" {
		node["fingerprint"] = pin
	}
	iw, ierr := insecureWarnings(line, proto, "tls", q, node)
	if ierr != nil {
		return nil, "", nil, ierr
	}
	warns = append(warns, iw...)
	if w := unknownParamsWarning(line, proto, q, hysteria2Known); w != "" {
		warns = append(warns, w)
	}
	return node, fragmentHint, warns, nil
}

// bandwidthValue 把 "10" 转为整数，其余（如 "10 Mbps"）保留字符串；mihomo 两者都接受。
func bandwidthValue(raw string) any {
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n >= 0 {
		return n
	}
	return raw
}

// ---- tuic ----

var tuicKnown = setOf(
	"sni", "alpn", "congestion_control", "congestion-controller", "congestion-control",
	"udp_relay_mode", "udp-relay-mode", "allow_insecure", "allowinsecure", "insecure",
	"skip-cert-verify", "disable_sni", "disable-sni", "reduce_rtt", "reduce-rtt",
)

func buildTuic(line int, body, queryRaw, fragmentHint string) (map[string]any, string, []string, error) {
	const proto = "tuic"
	q, err := parseQuery(queryRaw)
	if err != nil {
		return nil, "", nil, fieldErr(line, proto, "query 字段无效")
	}
	userinfo, hostport, has := splitUserinfo(strings.TrimSuffix(strings.TrimSpace(body), "/"))
	if !has || userinfo == "" {
		return nil, "", nil, fieldErr(line, proto, "缺少 uuid")
	}
	decoded, uerr := url.PathUnescape(userinfo)
	if uerr != nil {
		return nil, "", nil, fieldErr(line, proto, "userinfo 字段无效")
	}
	uuidVal, password, hasPass := strings.Cut(decoded, ":")
	if !hasPass {
		if strings.TrimSpace(uuidVal) == "" {
			return nil, "", nil, fieldErr(line, proto, "缺少 uuid")
		}
		return nil, "", nil, fieldErr(line, proto, "缺少 password")
	}
	if strings.TrimSpace(uuidVal) == "" {
		return nil, "", nil, fieldErr(line, proto, "缺少 uuid")
	}
	if strings.TrimSpace(password) == "" {
		return nil, "", nil, fieldErr(line, proto, "缺少 password")
	}
	if !validUUID(uuidVal) {
		return nil, "", nil, fieldErr(line, proto, "uuid 无效")
	}
	host, port, herr := parseHostPort(hostport)
	if herr != nil {
		return nil, "", nil, mapHostPortErr(line, proto, herr)
	}
	node := map[string]any{
		"type":     "tuic",
		"server":   host,
		"port":     port,
		"uuid":     uuidVal,
		"password": password,
	}
	var warns []string
	if sni := firstNonEmpty(q["sni"]); sni != "" {
		node["sni"] = sni
	}
	setList(node, "alpn", q["alpn"])
	if cc := firstNonEmpty(q["congestion_control"], q["congestion-controller"], q["congestion-control"]); cc != "" {
		node["congestion-controller"] = strings.ToLower(cc)
	}
	if mode := firstNonEmpty(q["udp_relay_mode"], q["udp-relay-mode"]); mode != "" {
		node["udp-relay-mode"] = strings.ToLower(mode)
	}
	if val, present, valid := queryBool(q, "disable_sni", "disable-sni"); present {
		if !valid {
			return nil, "", nil, fieldErr(line, proto, "disable_sni 字段无效")
		}
		if val {
			node["disable-sni"] = true
		}
	}
	if val, present, valid := queryBool(q, "reduce_rtt", "reduce-rtt"); present {
		if !valid {
			return nil, "", nil, fieldErr(line, proto, "reduce_rtt 字段无效")
		}
		if val {
			node["reduce-rtt"] = true
		}
	}
	iw, ierr := insecureWarnings(line, proto, "tls", q, node)
	if ierr != nil {
		return nil, "", nil, ierr
	}
	warns = append(warns, iw...)
	if w := unknownParamsWarning(line, proto, q, tuicKnown); w != "" {
		warns = append(warns, w)
	}
	return node, fragmentHint, warns, nil
}

// ---- socks5 ----

func buildSocks5(line int, body, queryRaw, fragmentHint string) (map[string]any, string, []string, error) {
	const proto = "socks5"
	q, err := parseQuery(queryRaw)
	if err != nil {
		return nil, "", nil, fieldErr(line, proto, "query 字段无效")
	}
	userinfo, hostport, has := splitUserinfo(strings.TrimSuffix(strings.TrimSpace(body), "/"))
	host, port, herr := parseHostPort(hostport)
	if herr != nil {
		return nil, "", nil, mapHostPortErr(line, proto, herr)
	}
	node := map[string]any{
		"type":   "socks5",
		"server": host,
		"port":   port,
		"udp":    true,
	}
	var warns []string
	if has && userinfo != "" {
		decoded, uerr := url.PathUnescape(userinfo)
		if uerr != nil || strings.ContainsAny(decoded, "\r\n") {
			return nil, "", nil, fieldErr(line, proto, "userinfo 字段无效")
		}
		if user, pass, ok := strings.Cut(decoded, ":"); ok {
			if user != "" {
				node["username"] = user
			}
			if pass != "" {
				node["password"] = pass
			}
		} else {
			node["username"] = decoded
		}
	}
	if w := unknownParamsWarning(line, proto, q, map[string]bool{}); w != "" {
		warns = append(warns, w)
	}
	return node, fragmentHint, warns, nil
}

// setOf 构造字符串集合。
func setOf(keys ...string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, key := range keys {
		out[key] = true
	}
	return out
}
