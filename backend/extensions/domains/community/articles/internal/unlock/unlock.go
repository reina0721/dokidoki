// Package unlock implements pure-stdlib salted password hashing and stateless
// HMAC-SHA256 article unlock tokens invalidated automatically upon password rotation.
package unlock

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
)

const hashRounds = 4096

// HashPassword derives a salted iterated HMAC-SHA256 password verifier string.
func HashPassword(password string, random io.Reader) (string, error) {
	var salt [16]byte
	if _, err := io.ReadFull(entropy.Reader(random), salt[:]); err != nil {
		return "", err
	}
	dk := deriveKey([]byte(password), salt[:])
	return "s256$" + hex.EncodeToString(salt[:]) + "$" + hex.EncodeToString(dk), nil
}

// VerifyPassword checks password against an encoded HashPassword string in constant time.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(strings.TrimSpace(encoded), "$")
	if len(parts) != 3 || parts[0] != "s256" {
		return false
	}
	salt, err1 := hex.DecodeString(parts[1])
	want, err2 := hex.DecodeString(parts[2])
	if err1 != nil || err2 != nil || len(salt) != 16 || len(want) != sha256.Size {
		return false
	}
	got := deriveKey([]byte(password), salt)
	return subtle.ConstantTimeCompare(got, want) == 1
}

func deriveKey(password, salt []byte) []byte {
	mac := hmac.New(sha256.New, password)
	_, _ = mac.Write(salt)
	cur := mac.Sum(nil)
	res := make([]byte, len(cur))
	copy(res, cur)
	for i := 1; i < hashRounds; i++ {
		mac.Reset()
		_, _ = mac.Write(cur)
		cur = mac.Sum(cur[:0])
		for j := range res {
			res[j] ^= cur[j]
		}
	}
	return res
}

// Signer issues and verifies stateless HMAC unlock tokens bound to (articleID, passwordHash, expiresAt).
type Signer struct {
	secret [32]byte
}

// NewSigner initializes a Signer from random (falling back to entropy.Reader).
func NewSigner(random io.Reader) *Signer {
	s := &Signer{}
	_, _ = io.ReadFull(entropy.Reader(random), s.secret[:])
	return s
}

// Issue signs an unlock token valid until expiresAtMillis and bound to the article's current passwordHash.
func (s *Signer) Issue(articleID, passwordHash string, expiresAtMillis int64) string {
	if s == nil {
		s = NewSigner(nil)
	}
	expStr := strconv.FormatInt(expiresAtMillis, 10)
	sig := s.computeMAC(articleID, passwordHash, expStr)
	raw := fmt.Sprintf("%s.%s", expStr, hex.EncodeToString(sig))
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// Verify checks token signature, article binding, passwordHash generation, and expiry in constant time.
func (s *Signer) Verify(token, articleID, passwordHash string, nowMillis int64) bool {
	if s == nil || strings.TrimSpace(token) == "" || articleID == "" || passwordHash == "" {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(token))
	if err != nil {
		return false
	}
	expStr, sigHex, ok := strings.Cut(string(decoded), ".")
	if !ok {
		return false
	}
	expMillis, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || expMillis <= nowMillis {
		return false
	}
	gotSig, err := hex.DecodeString(sigHex)
	if err != nil || len(gotSig) != sha256.Size {
		return false
	}
	wantSig := s.computeMAC(articleID, passwordHash, expStr)
	return subtle.ConstantTimeCompare(gotSig, wantSig) == 1
}

func (s *Signer) computeMAC(articleID, passwordHash, expStr string) []byte {
	mac := hmac.New(sha256.New, s.secret[:])
	_, _ = mac.Write([]byte(articleID))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(passwordHash))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(expStr))
	return mac.Sum(nil)
}
