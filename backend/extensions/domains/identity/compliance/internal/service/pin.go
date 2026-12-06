package service

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	pinArgonMemoryKiB uint32 = 32 * 1024 // 32 MiB
	pinArgonTime      uint32 = 3
	pinArgonThreads   uint8  = 2
	pinArgonKeyLen    uint32 = 32
	pinArgonSaltLen          = 16
)

// ValidPin reports whether raw is a 4-6 digit ASCII guardian PIN.
func ValidPin(raw string) bool {
	if len(raw) < 4 || len(raw) > 6 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return false
		}
	}
	return true
}

// HashPin encodes a validated guardian PIN as an Argon2id PHC string.
func HashPin(pin string) (string, error) {
	if !ValidPin(pin) {
		return "", errors.New("invalid pin format")
	}
	var salt [pinArgonSaltLen]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pin), salt[:], pinArgonTime, pinArgonMemoryKiB, pinArgonThreads, pinArgonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, pinArgonMemoryKiB, pinArgonTime, pinArgonThreads,
		base64.RawStdEncoding.EncodeToString(salt[:]),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifyPin checks a candidate guardian PIN against an Argon2id PHC string in constant time.
func VerifyPin(stored, candidate string) bool {
	if !ValidPin(candidate) {
		return false
	}
	mem, iterations, threads, salt, expected, err := parseArgon2id(stored)
	if err != nil {
		return false
	}
	actual := argon2.IDKey([]byte(candidate), salt, iterations, mem, threads, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func parseArgon2id(encoded string) (mem, iterations uint32, threads uint8, salt, hash []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return 0, 0, 0, nil, nil, errors.New("unsupported hash format")
	}
	if parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return 0, 0, 0, nil, nil, errors.New("unsupported argon2 version")
	}
	var m64, t64, p64 uint64
	for param := range strings.SplitSeq(parts[3], ",") {
		k, v, ok := strings.Cut(param, "=")
		if !ok {
			return 0, 0, 0, nil, nil, errors.New("malformed argon2 params")
		}
		n, perr := strconv.ParseUint(v, 10, 32)
		if perr != nil || n == 0 {
			return 0, 0, 0, nil, nil, errors.New("invalid argon2 param value")
		}
		switch k {
		case "m":
			m64 = n
		case "t":
			t64 = n
		case "p":
			p64 = n
		default:
			return 0, 0, 0, nil, nil, errors.New("unknown argon2 param")
		}
	}
	if m64 == 0 || t64 == 0 || p64 == 0 || p64 > 255 {
		return 0, 0, 0, nil, nil, errors.New("incomplete argon2 params")
	}
	salt, err = base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return 0, 0, 0, nil, nil, errors.New("invalid argon2 salt")
	}
	hash, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(hash) == 0 {
		return 0, 0, 0, nil, nil, errors.New("invalid argon2 digest")
	}
	return uint32(m64), uint32(t64), uint8(p64), salt, hash, nil
}
