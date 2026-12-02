package proof

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

func TestFactorRFC6238(t *testing.T) {
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	for _, test := range []struct {
		ts   int64
		code string
	}{{59, "287082"}, {1111111109, "081804"}, {1234567890, "005924"}} {
		if !validTOTP(secret, test.code, time.Unix(test.ts, 0), 0) {
			t.Fatalf("RFC 6238 mismatch at %d", test.ts)
		}
	}
	if validTOTP(secret, "287082", time.Unix(89, 0), 0) || !validTOTP(secret, "287082", time.Unix(89, 0), 1) {
		t.Fatal("incorrect TOTP window")
	}
	if !validTOTP(strings.ToLower(secret)+"====", "287082", time.Unix(59, 0), 0) {
		t.Fatal("stored lowercase, padded secret rejected")
	}
	for _, invalid := range []string{"", "====", " " + secret, secret + " "} {
		if validTOTP(invalid, "287082", time.Unix(59, 0), 0) {
			t.Fatal("malformed secret accepted")
		}
	}
}
