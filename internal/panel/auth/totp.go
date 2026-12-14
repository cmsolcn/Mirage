package auth

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"strings"
	"time"
)

const (
	totpPeriod = 30
	totpDigits = 6
)

// VerifyTOTP 校验 RFC 6238 TOTP（SHA-1/30s/6 位，允许 ±1 窗口）。
func VerifyTOTP(secret, code string, now time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return false
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil || len(key) == 0 {
		return false
	}
	step := now.Unix() / totpPeriod
	for _, offset := range []int64{-1, 0, 1} {
		if subtle.ConstantTimeCompare([]byte(totpCode(key, step+offset)), []byte(code)) == 1 {
			return true
		}
	}
	return false
}

func totpCode(key []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := int(sum[len(sum)-1] & 0x0f)
	binaryVal := (uint32(sum[offset])&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])
	mod := binaryVal % 1000000
	digits := make([]byte, totpDigits)
	for i := totpDigits - 1; i >= 0; i-- {
		digits[i] = byte('0' + mod%10)
		mod /= 10
	}
	return string(digits)
}
