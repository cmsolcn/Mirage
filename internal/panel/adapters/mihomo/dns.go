package mihomo

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

const dnsQueryTimeout = 5 * time.Second

// dnsTypeNames 把 mihomo /dns/query 返回的数值类型映射为记录类型名（P14）。
var dnsTypeNames = map[int]string{
	1: "A", 2: "NS", 5: "CNAME", 6: "SOA", 12: "PTR", 15: "MX", 16: "TXT",
	28: "AAAA", 33: "SRV", 64: "SVCB", 65: "HTTPS", 257: "CAA",
}

// dnsRCodes 把 DNS 响应码数值映射为文本。
var dnsRCodes = map[int]string{
	0: "NOERROR", 1: "FORMERR", 2: "SERVFAIL", 3: "NXDOMAIN", 4: "NOTIMP", 5: "REFUSED",
}

// allowedDNSTypes 是允许查询的记录类型白名单（不暴露 ANY）。
var allowedDNSTypes = map[string]bool{
	"A": true, "AAAA": true, "CNAME": true, "MX": true, "NS": true, "PTR": true,
	"TXT": true, "SRV": true, "HTTPS": true, "SVCB": true, "CAA": true,
}

// dnsQueryResponse 是 mihomo /dns/query 的响应（只取需要的字段）。
type dnsQueryResponse struct {
	Status int `json:"Status"`
	Answer []struct {
		Name string `json:"name"`
		Type int    `json:"type"`
		TTL  int    `json:"TTL"`
		Data string `json:"data"`
	} `json:"Answer"`
}

// DNSQuery 实现 core.DNSTester：经内核 DNS 模块解析单个域名。
func (a *Adapter) DNSQuery(ctx context.Context, name, qtype string) (*core.DNSResult, error) {
	name = strings.TrimSpace(name)
	qtype = strings.ToUpper(strings.TrimSpace(qtype))
	if qtype == "" {
		qtype = "A"
	}
	if !allowedDNSTypes[qtype] {
		return nil, fmt.Errorf("不支持的查询类型 %q", qtype)
	}
	path := "/dns/query?name=" + url.QueryEscape(name) + "&type=" + url.QueryEscape(qtype)
	var raw dnsQueryResponse
	if err := a.doJSON(ctx, path, dnsQueryTimeout, &raw); err != nil {
		return nil, err
	}
	res := &core.DNSResult{
		Status:  raw.Status,
		RCode:   dnsRCode(raw.Status),
		Answers: make([]core.DNSAnswer, 0, len(raw.Answer)),
	}
	for _, item := range raw.Answer {
		res.Answers = append(res.Answers, core.DNSAnswer{
			Name: item.Name,
			Type: dnsTypeName(item.Type),
			TTL:  item.TTL,
			Data: item.Data,
		})
	}
	return res, nil
}

func dnsTypeName(code int) string {
	if name, ok := dnsTypeNames[code]; ok {
		return name
	}
	return fmt.Sprintf("TYPE%d", code)
}

func dnsRCode(code int) string {
	if name, ok := dnsRCodes[code]; ok {
		return name
	}
	return fmt.Sprintf("RCODE%d", code)
}

// 编译期断言：mihomo 适配器实现 DNS 查询能力（P14）。
var _ core.DNSTester = (*Adapter)(nil)
