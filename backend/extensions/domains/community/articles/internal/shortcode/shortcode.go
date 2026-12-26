// Package shortcode implements a pure-stdlib versioned bijective Base58 short-code
// encoder/decoder ("DA1...") for positive 48-bit sequential article numbers (cv<articleNo>)
// and unified public reference parsing across articleNo, cv<articleNo>, DA1..., and UUIDv7.
package shortcode

import (
	"errors"
	"strconv"
	"strings"
)

const (
	Prefix   = "DA1"
	alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	base     = uint64(58)
	mask24   = uint64((1 << 24) - 1)
	maxID    = int64((1 << 48) - 1)
	codeLen  = 9
)

// RefKind classifies a public {articleRef} path or query token.
type RefKind int

const (
	RefEmpty RefKind = iota
	RefArticleID
	RefArticleNo
	RefInvalidCode
)

var (
	ErrInvalidID   = errors.New("article number out of shortcode range")
	ErrInvalidCode = errors.New("invalid article shortcode")
	roundKeys      = [4]uint64{0x6B4D29, 0x9F2C73, 0x4E81A5, 0xB37D1F}
)

func feistelRound(v, k uint64) uint64 {
	x := ((v ^ k) * 0x9E3779B1) & mask24
	return (x ^ (x >> 11)) & mask24
}

func permute48(n uint64) uint64 {
	l := (n >> 24) & mask24
	r := n & mask24
	for _, k := range roundKeys {
		l, r = r, (l^feistelRound(r, k))&mask24
	}
	return (l << 24) | r
}

func unpermute48(n uint64) uint64 {
	l := (n >> 24) & mask24
	r := n & mask24
	for i := len(roundKeys) - 1; i >= 0; i-- {
		l, r = (r^feistelRound(l, roundKeys[i]))&mask24, l
	}
	return (l << 24) | r
}

// Encode maps a positive int64 articleNo (1..2^48-1) bijectively into a 12-char "DA1..." shortcode.
func Encode(articleNo int64) (string, error) {
	if articleNo <= 0 || articleNo > maxID {
		return "", ErrInvalidID
	}
	val := permute48(uint64(articleNo))
	var buf [codeLen]byte
	for i := codeLen - 1; i >= 0; i-- {
		buf[i] = alphabet[val%base]
		val /= base
	}
	return Prefix + string(buf[:]), nil
}

// MustEncode encodes articleNo or returns "" when articleNo <= 0.
func MustEncode(articleNo int64) string {
	code, err := Encode(articleNo)
	if err != nil {
		return ""
	}
	return code
}

// Decode inverts a 12-char "DA1..." shortcode back into its unique positive int64 articleNo.
func Decode(code string) (int64, error) {
	body, ok := strings.CutPrefix(strings.TrimSpace(code), Prefix)
	if !ok || len(body) != codeLen {
		return 0, ErrInvalidCode
	}
	var val uint64
	for i := 0; i < len(body); i++ {
		d := strings.IndexByte(alphabet, body[i])
		if d < 0 {
			return 0, ErrInvalidCode
		}
		val = val*base + uint64(d)
	}
	if val > uint64(maxID) {
		return 0, ErrInvalidCode
	}
	id := int64(unpermute48(val))
	if id <= 0 || id > maxID {
		return 0, ErrInvalidCode
	}
	return id, nil
}

// FormatCV formats a positive articleNo as "cv<articleNo>" (or "" when articleNo <= 0).
func FormatCV(articleNo int64) string {
	if articleNo <= 0 {
		return ""
	}
	return "cv" + strconv.FormatInt(articleNo, 10)
}

// ParseRef classifies raw into RefArticleNo (from "10042", "cv10042", "CV10042", or "DA1..."),
// RefInvalidCode (malformed "DA1..." or non-positive "cv0"), or RefArticleID (UUIDv7 / direct ID).
func ParseRef(raw string) (RefKind, string, int64) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return RefEmpty, "", 0
	}
	if strings.HasPrefix(s, Prefix) {
		no, err := Decode(s)
		if err != nil {
			return RefInvalidCode, "", 0
		}
		return RefArticleNo, "", no
	}
	if len(s) >= 3 && (s[0] == 'c' || s[0] == 'C') && (s[1] == 'v' || s[1] == 'V') && isPositiveDigits(s[2:]) {
		no, err := strconv.ParseInt(s[2:], 10, 64)
		if err != nil || no <= 0 || no > maxID {
			return RefInvalidCode, "", 0
		}
		return RefArticleNo, "", no
	}
	if isPositiveDigits(s) {
		no, err := strconv.ParseInt(s, 10, 64)
		if err != nil || no <= 0 || no > maxID {
			return RefInvalidCode, "", 0
		}
		return RefArticleNo, "", no
	}
	return RefArticleID, s, 0
}

func isPositiveDigits(s string) bool {
	if len(s) == 0 || len(s) > 15 || s[0] == '0' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
