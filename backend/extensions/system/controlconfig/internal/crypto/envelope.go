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
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	prefix          = "enc:v1:"
	defaultKeyID    = "k1"
	masterKeyFile   = "master.key"
	masterKeyLength = 32
)

var (
	ErrMissingMasterKey  = errors.New("controlconfig: CONFIG_MASTER_KEY is required to encrypt or decrypt sensitive fields")
	ErrInvalidCiphertext = errors.New("controlconfig: invalid encrypted configuration value")
)

// LoadOrGenerateMasterKey loads the base64 master key from <dataDir>/master.key.
// When the file does not exist, it generates 32 cryptographically random bytes,
// atomically creates <dataDir>/master.key with owner-only access, and
// returns the encoded key. Concurrent creators converge on the same key file.
func LoadOrGenerateMasterKey(dataDir string) (string, error) {
	return loadOrGenerateMasterKeyWith(dataDir, os.Link, 10*time.Millisecond)
}

func loadOrGenerateMasterKeyWith(dataDir string, linkFn func(oldname, newname string) error, retryDelay time.Duration) (string, error) {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		dir = "./data"
	}
	keyPath := filepath.Join(dir, masterKeyFile)
	if existing, ok, err := readMasterKeyFile(keyPath); err != nil {
		return "", err
	} else if ok {
		return existing, nil
	}

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("create master key directory %q: %w", dir, err)
	}

	var keyBytes [masterKeyLength]byte
	if _, err := rand.Read(keyBytes[:]); err != nil {
		return "", fmt.Errorf("generate master key bytes: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(keyBytes[:])

	tmpFile, err := createPrivateKeyFile(dir)
	if err != nil {
		return "", fmt.Errorf("create temporary master key file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = os.Remove(tmpPath) // best-effort cleanup of temp key file on error path or after link
	}()

	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close() // best-effort close while returning primary Chmod error
		return "", fmt.Errorf("chmod temporary master key file: %w", err)
	}
	if _, err := tmpFile.WriteString(encoded + "\n"); err != nil {
		_ = tmpFile.Close() // best-effort close while returning primary WriteString error
		return "", fmt.Errorf("write temporary master key file: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close() // best-effort close while returning primary Sync error
		return "", fmt.Errorf("sync temporary master key file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return "", fmt.Errorf("close temporary master key file: %w", err)
	}

	if err := linkFn(tmpPath, keyPath); err != nil {
		if errors.Is(err, os.ErrExist) {
			return readExistingMasterKeyWithRetry(keyPath, retryDelay)
		}
		// Filesystem does not support hard links: fall back ONLY to exclusive file creation
		// (O_CREATE|O_EXCL / CREATE_NEW) so an existing master.key is never clobbered.
		exclFile, exclErr := createExclusivePrivateKeyFile(keyPath)
		if exclErr != nil {
			if errors.Is(exclErr, os.ErrExist) {
				return readExistingMasterKeyWithRetry(keyPath, retryDelay)
			}
			return "", fmt.Errorf("create master key file %q: %w", keyPath, errors.Join(err, exclErr))
		}
		if chmodErr := exclFile.Chmod(0o600); chmodErr != nil {
			_ = exclFile.Close()   // best-effort close while returning primary Chmod error
			_ = os.Remove(keyPath) // best-effort cleanup of newly created partial key file
			return "", fmt.Errorf("chmod master key file %q: %w", keyPath, chmodErr)
		}
		if _, wErr := exclFile.WriteString(encoded + "\n"); wErr != nil {
			_ = exclFile.Close()   // best-effort close while returning primary WriteString error
			_ = os.Remove(keyPath) // best-effort cleanup of newly created partial key file
			return "", fmt.Errorf("write master key file %q: %w", keyPath, wErr)
		}
		if syncErr := exclFile.Sync(); syncErr != nil {
			_ = exclFile.Close()   // best-effort close while returning primary Sync error
			_ = os.Remove(keyPath) // best-effort cleanup of newly created partial key file
			return "", fmt.Errorf("sync master key file %q: %w", keyPath, syncErr)
		}
		if closeErr := exclFile.Close(); closeErr != nil {
			return "", fmt.Errorf("close master key file %q: %w", keyPath, closeErr)
		}
	}

	if err := os.Chmod(keyPath, 0o600); err != nil {
		return "", fmt.Errorf("enforce master key file permissions %q: %w", keyPath, err)
	}
	return encoded, nil
}

func readExistingMasterKeyWithRetry(keyPath string, retryDelay time.Duration) (string, error) {
	const maxAttempts = 5
	var lastErr error
	for attempt := range maxAttempts {
		existing, ok, err := readMasterKeyFile(keyPath)
		if err == nil && ok {
			return existing, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("master key file %q disappeared during concurrent initialization", keyPath)
		}
		if attempt+1 < maxAttempts && retryDelay > 0 {
			time.Sleep(retryDelay * time.Duration(attempt+1))
		}
	}
	return "", fmt.Errorf("existing master key file %q is unreadable (refusing to overwrite): %w", keyPath, lastErr)
}

func readMasterKeyFile(keyPath string) (string, bool, error) {
	raw, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read master key file %q: %w", keyPath, err)
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return "", false, fmt.Errorf("master key file %q is empty", keyPath)
	}
	return trimmed, true, nil
}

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
