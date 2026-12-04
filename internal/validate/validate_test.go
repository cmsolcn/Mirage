package validate

import (
	"errors"
	"strings"
	"testing"
)

const validCandidate = `proxies:
  - name: node-a
    type: vless
    server: example.com
    port: 443
  - name: node-b
    type: vless
    server: example.org
    port: 8443
proxy-groups:
  - name: PROXY
    type: select
    proxies: [node-a, node-b, DIRECT]
rules:
  - DOMAIN-SUFFIX,example.com,PROXY
  - GEOIP,CN,DIRECT
  - MATCH,PROXY
`

func TestL1Valid(t *testing.T) {
	if err := L1([]byte(validCandidate)); err != nil {
		t.Fatalf("L1 期望通过，得到错误: %v", err)
	}
}

func TestL1Invalid(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		wantSub string
	}{
		{"bad-yaml", "proxies: [\n", "不是合法 YAML"},
		{"empty", "", "为空"},
		{"no-proxies", "rules:\n  - MATCH,DIRECT\n", "proxies 为空"},
		{"proxy-no-name", "proxies:\n  - {type: vless}\n", "缺少非空 name"},
		{"proxy-dup-name", "proxies:\n  - {name: a}\n  - {name: a}\n", "节点名重复"},
		{"group-dup-name", "proxies:\n  - {name: a}\nproxy-groups:\n  - {name: G}\n  - {name: G}\n", "分组名重复"},
		{"rule-not-string", "proxies:\n  - {name: a}\nrules:\n  - 123\n", "必须是字符串"},
		{"rule-missing-policy", "proxies:\n  - {name: a}\nrules:\n  - MATCH\n", "格式不合法"},
		{"rule-unknown-policy", "proxies:\n  - {name: a}\nproxy-groups:\n  - {name: PROXY, type: select, proxies: [a]}\nrules:\n  - MATCH,MISSING\n", "不存在"},
		{"rule-unbalanced", "proxies:\n  - {name: a}\nproxy-groups:\n  - {name: PROXY}\nrules:\n  - AND,((DOMAIN,a),PROXY\n", "格式不合法"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := L1([]byte(tc.yaml))
			if err == nil {
				t.Fatalf("期望校验失败，得到 nil")
			}
			if !errors.Is(err, ErrInvalid) {
				t.Errorf("错误应 wrap ErrInvalid，得到 %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("错误 %q 应包含 %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestL1AllowsBuiltinAndLogicalRules(t *testing.T) {
	doc := `proxies:
  - name: node-a
proxy-groups:
  - name: PROXY
    type: select
    proxies: [node-a]
rules:
  - AND,((NETWORK,tcp),(DST-PORT,443)),REJECT
  - MATCH,PASS
`
	if err := L1([]byte(doc)); err != nil {
		t.Fatalf("逻辑规则与内置策略应合法，得到错误: %v", err)
	}
}

func TestSplitRuleFields(t *testing.T) {
	fields, ok := splitRuleFields("AND,((DOMAIN,example.com),(NETWORK,tcp)),REJECT")
	if !ok {
		t.Fatal("splitRuleFields 应成功")
	}
	want := []string{"AND", "((DOMAIN,example.com),(NETWORK,tcp))", "REJECT"}
	if len(fields) != len(want) {
		t.Fatalf("fields = %v，期望 %v", fields, want)
	}
	for i := range want {
		if fields[i] != want[i] {
			t.Errorf("fields[%d] = %q，期望 %q", i, fields[i], want[i])
		}
	}
	if _, ok := splitRuleFields("MATCH"); ok {
		t.Error("单字段规则应不合法")
	}
}
