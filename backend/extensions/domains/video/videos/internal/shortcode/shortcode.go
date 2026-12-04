// Package shortcode implements a pure-stdlib versioned bijective Base58 short-code
// encoder/decoder ("DK1...") for positive 48-bit sequential video IDs (Decision D4).
package shortcode

import (
	"errors"
	"strings"
)

const (
	Prefix   = "DK1"
	alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	base     = uint64(58)
	mask24   = uint64((1 << 24) - 1)
	maxID    = int64((1 << 48) - 1)
	codeLen  = 9
)

var (
	ErrInvalidID   = errors.New("video ID out of shortcode range")
	ErrInvalidCode = errors.New("invalid video shortcode")
	roundKeys      = [4]uint64{0x5A3C91, 0xA71E4B, 0x3D82F7, 0xC49B63}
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

// Encode maps a positive int64 videoId (1..2^48-1) bijectively into a fixed-length "DK1..." shortcode.
func Encode(videoID int64) (string, error) {
	if videoID <= 0 || videoID > maxID {
		return "", ErrInvalidID
	}
	val := permute48(uint64(videoID))
	var buf [codeLen]byte
	for i := codeLen - 1; i >= 0; i-- {
		buf[i] = alphabet[val%base]
		val /= base
	}
	return Prefix + string(buf[:]), nil
}

// Decode inverts a "DK1..." shortcode back into its unique positive int64 videoId.
func Decode(code string) (int64, error) {
	body, ok := strings.CutPrefix(code, Prefix)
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
