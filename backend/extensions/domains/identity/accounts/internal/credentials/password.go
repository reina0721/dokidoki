package credentials

import (
	"github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
)

const accountAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// Both clients send SHA-256 hex. Node bcrypt handles other strings by taking their first 72 bytes.
func PasswordBytes(value string) []byte {
	if len(value) > 72 {
		value = value[:72]
	}
	return []byte(value)
}

// NewID preserves the account alphabet for UUIDs, session tokens and bootstrap hints.
func NewID(random entropy.Generator, size int) (string, error) {
	if random == nil {
		random = entropy.GenerateFunc(gonanoid.Generate)
	}
	return random.Generate(accountAlphabet, size)
}

// NewSession generates both values before any credential mutation.
func NewSession(random entropy.Generator) (string, string, error) {
	token, err := NewID(random, 64)
	if err != nil {
		return "", "", err
	}
	hint, err := NewID(random, 64)
	if err != nil {
		return "", "", err
	}
	return token, hint, nil
}
