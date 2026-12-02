package credentials

import (
	"github.com/matoous/go-nanoid/v2"
)

const accountAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// Both clients send SHA-256 hex. Node bcrypt handles other strings by taking their first 72 bytes.
func PasswordBytes(value string) []byte {
	bytes := []byte(value)
	if len(bytes) > 72 {
		return bytes[:72]
	}
	return bytes
}

func Token() string { return gonanoid.MustGenerate(accountAlphabet, 64) }
func UUID() string  { return gonanoid.MustGenerate(accountAlphabet, 24) }
