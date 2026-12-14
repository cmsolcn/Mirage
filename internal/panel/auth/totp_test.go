package auth

import (
	"testing"
	"time"
)

// RFC 6238 附录 B 的 SHA-1 测试向量（secret 为 ASCII "12345678901234567890"）。
const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestVerifyTOTPRFCVectors(t *testing.T) {
	cases := []struct {
		unix int64
		code string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	}
	for _, c := range cases {
		if !VerifyTOTP(rfcSecret, c.code, time.Unix(c.unix, 0)) {
			t.Fatalf("t=%d 的 TOTP 应通过", c.unix)
		}
	}
}

func TestVerifyTOTPWindowAndInvalid(t *testing.T) {
	now := time.Unix(1111111111, 0)
	if !VerifyTOTP(rfcSecret, "050471", now) {
		t.Fatal("当前窗口应通过")
	}
	if !VerifyTOTP(rfcSecret, "081804", now.Add(-30*time.Second)) {
		t.Fatal("-1 窗口应通过")
	}
	if VerifyTOTP(rfcSecret, "000000", now) {
		t.Fatal("错误码不应通过")
	}
	if VerifyTOTP("not-base32!!!", "123456", now) {
		t.Fatal("非法 secret 不应通过")
	}
	if VerifyTOTP(rfcSecret, "12345", now) {
		t.Fatal("长度错误不应通过")
	}
}
