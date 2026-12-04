package model

import (
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestDurationUnmarshal(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		want    time.Duration
		wantErr string
	}{
		{name: "秒", yaml: `"20s"`, want: 20 * time.Second},
		{name: "分钟", yaml: `"1m30s"`, want: 90 * time.Second},
		{name: "非法字符串", yaml: `"abc"`, wantErr: "非法时长"},
		{name: "零时长", yaml: `"0s"`, wantErr: "必须大于 0"},
		{name: "负时长", yaml: `"-1s"`, wantErr: "必须大于 0"},
		{name: "纯数字", yaml: `20`, wantErr: "非法时长"},
		{name: "映射", yaml: `{a: 1}`, wantErr: "必须是字符串"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var d Duration
			err := yaml.Unmarshal([]byte(tc.yaml), &d)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("期望错误，得到 %v", d)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("错误 = %v，期望包含 %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("期望成功，得到错误: %v", err)
			}
			if got := d.Duration(); got != tc.want {
				t.Errorf("Duration() = %v，期望 %v", got, tc.want)
			}
		})
	}
}

func TestDurationMarshal(t *testing.T) {
	got, err := yaml.Marshal(Duration(90 * time.Second))
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if string(got) != "1m30s\n" {
		t.Errorf("Marshal = %q，期望 %q", got, "1m30s\n")
	}
}

func TestDurationString(t *testing.T) {
	d := Duration(45 * time.Second)
	if d.String() != "45s" {
		t.Errorf("String() = %q，期望 45s", d.String())
	}
}
