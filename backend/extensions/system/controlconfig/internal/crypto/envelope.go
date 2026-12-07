// Package crypto provides AES-256-GCM envelope encryption for sensitive
// control-plane configuration values persisted in ConfigStore.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const (
	prefix       = "enc:v1:"
	defaultKeyID = "k1"
)

var (
	ErrMissingMasterKey  = errors.New("controlconfig: CONFIG_MASTER_KEY is required to encrypt or decrypt sensitive fields")
	ErrInvalidCiphertext = errors.New("controlconfig: invalid encrypted configuration value")
)

// Box encrypts and decrypts sensitive configuration field values with key rotation awareness.
type Box struct {
	keyID string
	aead  cipher.AEAD
}

// NewBox constructs a Box from rawMasterKey. If rawMasterKey is empty, the returned Box
// operates in disabled mode and rejects encryption/decryption of sensitive fields cleanly
// unless a master key is provided.
func NewBox(keyID, rawMasterKey string) (*Box, error) {
	trimmed := strings.TrimSpace(rawMasterKey)
	if trimmed == "" {
		return &Box{}, nil
	}
	id := strings.TrimSpace(keyID)
	if id == "" {
		id = defaultKeyID
	}
	key := deriveKey(trimmed)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{keyID: id, aead: aead}, nil
}

func deriveKey(raw string) [32]byte {
	if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil && len(decoded) == 32 {
		var out [32]byte
		copy(out[:], decoded)
		return out
	}
	if decoded, err := base64.RawURLEncoding.DecodeString(raw); err == nil && len(decoded) == 32 {
		var out [32]byte
		copy(out[:], decoded)
		return out
	}
	return sha256.Sum256([]byte(raw))
}

// Enabled reports whether a master key is configured.
func (b *Box) Enabled() bool {
	return b != nil && b.aead != nil
}

// IsEncrypted reports whether s carries the envelope ciphertext prefix.
func IsEncrypted(s string) bool {
	return strings.HasPrefix(s, prefix)
}

// Encrypt seals plaintext into an authenticated envelope token using namespace+field as AAD.
func (b *Box) Encrypt(namespace, fieldKey, plaintext string) (string, error) {
	if plaintext == "" || IsEncrypted(plaintext) {
		return plaintext, nil
	}
	if !b.Enabled() {
		return "", ErrMissingMasterKey
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	aad := []byte(namespace + ":" + fieldKey)
	sealed := b.aead.Seal(nonce, nonce, []byte(plaintext), aad)
	return fmt.Sprintf("%s%s:%s", prefix, b.keyID, base64.RawURLEncoding.EncodeToString(sealed)), nil
}

// Decrypt opens an authenticated envelope token bound to namespace+field AAD.
// Unencrypted legacy values pass through untouched so existing rows remain readable.
func (b *Box) Decrypt(namespace, fieldKey, value string) (string, error) {
	if !IsEncrypted(value) {
		return value, nil
	}
	if !b.Enabled() {
		return "", ErrMissingMasterKey
	}
	rest := strings.TrimPrefix(value, prefix)
	_, encoded, ok := strings.Cut(rest, ":")
	if !ok || encoded == "" {
		return "", ErrInvalidCiphertext
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	nsize := b.aead.NonceSize()
	if len(raw) <= nsize {
		return "", ErrInvalidCiphertext
	}
	aad := []byte(namespace + ":" + fieldKey)
	plain, err := b.aead.Open(nil, raw[:nsize], raw[nsize:], aad)
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	return string(plain), nil
}
