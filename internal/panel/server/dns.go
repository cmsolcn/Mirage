package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cmsolcn/mirage/internal/panel/core"
)

var (
	// errDNSNameEmpty / errDNSNameTooLong / errDNSNameInvalid 是 DNS 查询域名校验错误。
	errDNSNameEmpty   = errors.New("域名不能为空")
	errDNSNameTooLong = errors.New("域名过长（最多 253 字符）")
	errDNSNameInvalid = errors.New("域名包含非法字符（仅支持字母、数字、- . _）")
)

// dnsQueryTimeout 是单次 DNS 查询测试的上游超时（P14）。
const dnsQueryTimeout = 5 * time.Second

// allowedDNSQueryTypes 是 API 层允许的查询类型（与适配器白名单一致）。
var allowedDNSQueryTypes = map[string]bool{
	"A": true, "AAAA": true, "CNAME": true, "MX": true, "NS": true, "PTR": true,
	"TXT": true, "SRV": true, "HTTPS": true, "SVCB": true, "CAA": true,
}

// dnsQueryResponse 是 GET /api/v1/dns/query 的响应（P14）。
type dnsQueryResponse struct {
	Name    string           `json:"name"`
	Type    string           `json:"type"`
	RCode   string           `json:"rcode"`
	Status  int              `json:"status"`
	Answers []core.DNSAnswer `json:"answers"`
}

// handleDNSQuery 处理 GET /api/v1/dns/query?name=&type=（P14，只读）。
func (s *Server) handleDNSQuery(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if err := validateDNSName(name); err != nil {
		s.writeError(w, fmt.Errorf("%w: %s", errBadRequest, err.Error()))
		return
	}
	qtype := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("type")))
	if qtype == "" {
		qtype = "A"
	}
	if !allowedDNSQueryTypes[qtype] {
		s.writeError(w, fmt.Errorf("%w: 不支持的查询类型（支持 A/AAAA/CNAME/MX/NS/PTR/TXT/SRV/HTTPS/SVCB/CAA）", errBadRequest))
		return
	}
	tester, ok := s.core.(core.DNSTester)
	if !ok {
		s.writeError(w, fmt.Errorf("%w: 当前内核不支持 DNS 查询测试", core.ErrUnsupported))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dnsQueryTimeout)
	defer cancel()
	res, err := tester.DNSQuery(ctx, name, qtype)
	if err != nil {
		s.writeError(w, fmt.Errorf("DNS 查询失败：%w", err))
		return
	}
	answers := res.Answers
	if answers == nil {
		answers = []core.DNSAnswer{}
	}
	writeJSON(w, http.StatusOK, dnsQueryResponse{
		Name: name, Type: qtype, RCode: res.RCode, Status: res.Status, Answers: answers,
	})
}

// validateDNSName 校验查询域名：1–253 字符，仅允许字母/数字/-/./_（IDN 需先转 punycode）。
func validateDNSName(name string) error {
	if name == "" {
		return errDNSNameEmpty
	}
	if len(name) > 253 {
		return errDNSNameTooLong
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '.', r == '_':
		default:
			return errDNSNameInvalid
		}
	}
	return nil
}
