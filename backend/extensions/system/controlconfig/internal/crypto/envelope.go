// Package crypto provides AES-256-GCM envelope encryption for sensitive
// control-plane configuration values persisted in ConfigStore.
package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	prefix          = "enc:v1:"
	defaultKeyID    = "k1"
	masterKeyFile   = "master.key"
	keyringFile     = "keyring.json"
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

type persistedKeyring struct {
	ActiveKeyID   string            `json:"activeKeyId"`
	Keys          map[string]string `json:"keys"`
	LastRotatedAt int64             `json:"lastRotatedAt,omitempty"`
}

// GenerateRandomKey generates a cryptographically random 32-byte base64-encoded master key.
func GenerateRandomKey() (string, error) {
	var keyBytes [masterKeyLength]byte
	if _, err := rand.Read(keyBytes[:]); err != nil {
		return "", fmt.Errorf("generate master key bytes: %w", err)
	}
	return base64.StdEncoding.EncodeToString(keyBytes[:]), nil
}

// LoadOrGenerateKeyring loads <dataDir>/keyring.json if present, or migrates from
// <dataDir>/master.key (generating one if absent) into an initialized multi-key Box.
func LoadOrGenerateKeyring(dataDir, defaultID string) (*Box, error) {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		dir = "./data"
	}
	krPath := filepath.Join(dir, keyringFile)
	if raw, err := os.ReadFile(krPath); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		var kr persistedKeyring
		if jErr := json.Unmarshal(raw, &kr); jErr == nil && len(kr.Keys) > 0 {
			box, bErr := NewKeyringBox(kr.ActiveKeyID, kr.Keys, kr.LastRotatedAt)
			if bErr == nil && box.Enabled() {
				box.SetKeyringDir(dir)
				return box, nil
			}
		}
	}
	rawKey, err := LoadOrGenerateMasterKey(dir)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(defaultID)
	if id == "" {
		id = defaultKeyID
	}
	box, err := NewBox(id, rawKey)
	if err != nil {
		return nil, err
	}
	box.SetKeyringDir(dir)
	return box, nil
}

// PersistKeyring writes the Box's active and historical keys atomically to <dataDir>/keyring.json (0600)
// and updates <dataDir>/master.key to the active key so single-key tools remain compatible.
func PersistKeyring(dataDir string, b *Box) error {
	if b == nil || !b.Enabled() {
		return ErrMissingMasterKey
	}
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		dir = "./data"
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	b.mu.RLock()
	kr := persistedKeyring{
		ActiveKeyID:   b.keyID,
		Keys:          make(map[string]string, len(b.rawKeys)),
		LastRotatedAt: b.rotatedAt,
	}
	for k, v := range b.rawKeys {
		kr.Keys[k] = v
	}
	activeRaw := b.rawKeys[b.keyID]
	b.mu.RUnlock()

	encoded, err := json.MarshalIndent(kr, "", "  ")
	if err != nil {
		return err
	}
	if err := writePrivateFileAtomic(dir, filepath.Join(dir, keyringFile), append(encoded, '\n')); err != nil {
		return err
	}
	b.SetKeyringDir(dir)
	if activeRaw != "" {
		// Best-effort legacy single-key file mirror; keyring.json is already atomically persisted.
		_ = writePrivateFileAtomic(dir, filepath.Join(dir, masterKeyFile), []byte(activeRaw+"\n"))
	}
	return nil
}

func writePrivateFileAtomic(dir, finalPath string, data []byte) error {
	tmp, err := createPrivateKeyFile(dir)
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		// Best-effort removal of uncommitted temp key file on error paths.
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o600); err != nil {
		// Close temp file handle before removing it on Chmod failure.
		_ = tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		// Close temp file handle before removing it on Write failure.
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		// Close temp file handle before removing it on Sync failure.
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		cleanup()
		return err
	}
	return os.Chmod(finalPath, 0o600)
}

// Box encrypts and decrypts sensitive configuration field values with multi-key rotation support.
type Box struct {
	mu         sync.RWMutex
	keyID      string
	aead       cipher.AEAD
	ring       map[string]cipher.AEAD
	rawKeys    map[string]string
	order      []string
	rotatedAt  int64
	keyringDir string
}

// NewBox constructs a Box from rawMasterKey (also supporting comma-separated "id:key,id2:key2" rings).
// If rawMasterKey is empty, the returned Box operates in disabled mode.
func NewBox(keyID, rawMasterKey string) (*Box, error) {
	trimmed := strings.TrimSpace(rawMasterKey)
	if trimmed == "" {
		return &Box{}, nil
	}
	id := strings.TrimSpace(keyID)
	if id == "" {
		id = defaultKeyID
	}
	// Support inline multi-key ring specification "k1:base64,k2:base64" for stateless clusters.
	if strings.Contains(trimmed, ",") && strings.Contains(trimmed, ":") {
		keys := map[string]string{}
		var lastID string
		for part := range strings.SplitSeq(trimmed, ",") {
			kid, kval, ok := strings.Cut(strings.TrimSpace(part), ":")
			kid = strings.TrimSpace(kid)
			kval = strings.TrimSpace(kval)
			if ok && kid != "" && kval != "" {
				keys[kid] = kval
				lastID = kid
			}
		}
		if len(keys) > 0 {
			active := id
			if _, exists := keys[active]; !exists {
				active = lastID
			}
			return NewKeyringBox(active, keys, 0)
		}
	}
	return NewKeyringBox(id, map[string]string{id: trimmed}, 0)
}

// NewKeyringBox constructs a multi-key Box with activeKeyID for sealing and all keys available for opening.
func NewKeyringBox(activeKeyID string, rawKeys map[string]string, rotatedAt int64) (*Box, error) {
	if len(rawKeys) == 0 {
		return &Box{}, nil
	}
	ring := make(map[string]cipher.AEAD, len(rawKeys))
	copiedRaw := make(map[string]string, len(rawKeys))
	order := make([]string, 0, len(rawKeys))
	for rawID, rawSecret := range rawKeys {
		kid := strings.TrimSpace(rawID)
		sec := strings.TrimSpace(rawSecret)
		if kid == "" || sec == "" {
			continue
		}
		key := deriveKey(sec)
		block, err := aes.NewCipher(key[:])
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		ring[kid] = aead
		copiedRaw[kid] = sec
		order = append(order, kid)
	}
	if len(ring) == 0 {
		return &Box{}, nil
	}
	slices.Sort(order)
	active := strings.TrimSpace(activeKeyID)
	if _, ok := ring[active]; !ok {
		active = order[len(order)-1]
	}
	return &Box{
		keyID:     active,
		aead:      ring[active],
		ring:      ring,
		rawKeys:   copiedRaw,
		order:     order,
		rotatedAt: rotatedAt,
	}, nil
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
	if b == nil {
		return false
	}
	b.mu.RLock()
	ok := b.aead != nil
	b.mu.RUnlock()
	return ok
}

// Info returns the currently active key ID, sorted loaded key IDs, and last rotation timestamp.
func (b *Box) Info() (activeKeyID string, keyIDs []string, rotatedAt int64) {
	if b == nil {
		return "", nil, 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.keyID, slices.Clone(b.order), b.rotatedAt
}

// SetKeyringDir binds an on-disk keyring directory (<dir>/keyring.json) so Decrypt can
// transparently reload newly rotated sibling keys on unknown key ID encounters.
func (b *Box) SetKeyringDir(dir string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.keyringDir = strings.TrimSpace(dir)
	b.mu.Unlock()
}

// HasKey reports whether kid is currently loaded in the Box's keyring.
func (b *Box) HasKey(kid string) bool {
	if b == nil {
		return false
	}
	id := strings.TrimSpace(kid)
	if id == "" {
		return false
	}
	b.mu.RLock()
	_, ok := b.ring[id]
	b.mu.RUnlock()
	return ok
}

// PromoteLoadedKey promotes an already-loaded key ID in the ring to active sealing key.
func (b *Box) PromoteLoadedKey(kid string, rotatedAt int64) error {
	if b == nil {
		return ErrMissingMasterKey
	}
	id := strings.TrimSpace(kid)
	b.mu.Lock()
	defer b.mu.Unlock()
	aead, ok := b.ring[id]
	if !ok || aead == nil {
		return ErrMissingMasterKey
	}
	b.keyID = id
	b.aead = aead
	b.rotatedAt = rotatedAt
	return nil
}

func (b *Box) reloadFromDisk() bool {
	if b == nil {
		return false
	}
	b.mu.RLock()
	dir := b.keyringDir
	b.mu.RUnlock()
	if dir == "" {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(dir, keyringFile))
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return false
	}
	var kr persistedKeyring
	if err := json.Unmarshal(raw, &kr); err != nil || len(kr.Keys) == 0 {
		return false
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ring == nil {
		b.ring = map[string]cipher.AEAD{}
	}
	if b.rawKeys == nil {
		b.rawKeys = map[string]string{}
	}
	updated := false
	for rawID, rawSecret := range kr.Keys {
		kid := strings.TrimSpace(rawID)
		sec := strings.TrimSpace(rawSecret)
		if kid == "" || sec == "" {
			continue
		}
		if prevSec, exists := b.rawKeys[kid]; exists && prevSec == sec {
			continue
		}
		key := deriveKey(sec)
		block, cErr := aes.NewCipher(key[:])
		if cErr != nil {
			continue
		}
		aead, gErr := cipher.NewGCM(block)
		if gErr != nil {
			continue
		}
		b.ring[kid] = aead
		b.rawKeys[kid] = sec
		if !slices.Contains(b.order, kid) {
			b.order = append(b.order, kid)
		}
		updated = true
	}
	if updated {
		slices.Sort(b.order)
	}
	active := strings.TrimSpace(kr.ActiveKeyID)
	if aead, ok := b.ring[active]; ok && aead != nil && b.keyID != active {
		b.keyID = active
		b.aead = aead
		if kr.LastRotatedAt > b.rotatedAt {
			b.rotatedAt = kr.LastRotatedAt
		}
		updated = true
	}
	return updated
}

// ActivateKey adds (newKeyID, rawMasterKey) to the keyring and promotes it to active sealing key
// while keeping all previous keys loaded so existing ciphertexts remain readable during rotation.
func (b *Box) ActivateKey(newKeyID, rawMasterKey string, rotatedAt int64) error {
	if b == nil {
		return ErrMissingMasterKey
	}
	kid := strings.TrimSpace(newKeyID)
	sec := strings.TrimSpace(rawMasterKey)
	if kid == "" || sec == "" {
		return ErrMissingMasterKey
	}
	key := deriveKey(sec)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ring == nil {
		b.ring = map[string]cipher.AEAD{}
	}
	if b.rawKeys == nil {
		b.rawKeys = map[string]string{}
	}
	b.ring[kid] = aead
	b.rawKeys[kid] = sec
	if !slices.Contains(b.order, kid) {
		b.order = append(b.order, kid)
		slices.Sort(b.order)
	}
	b.keyID = kid
	b.aead = aead
	b.rotatedAt = rotatedAt
	return nil
}

// IsEncrypted reports whether s carries the envelope ciphertext prefix.
func IsEncrypted(s string) bool {
	return strings.HasPrefix(s, prefix)
}

// IsSealedWithActive reports whether value is already encrypted with the current active key ID.
func (b *Box) IsSealedWithActive(value string) bool {
	if !IsEncrypted(value) || b == nil {
		return false
	}
	rest := strings.TrimPrefix(value, prefix)
	kid, _, ok := strings.Cut(rest, ":")
	if !ok {
		return false
	}
	b.mu.RLock()
	active := b.keyID
	b.mu.RUnlock()
	return kid == active
}

// Encrypt seals plaintext into an authenticated envelope token using namespace+field as AAD.
func (b *Box) Encrypt(namespace, fieldKey, plaintext string) (string, error) {
	if plaintext == "" || IsEncrypted(plaintext) {
		return plaintext, nil
	}
	if b == nil {
		return "", ErrMissingMasterKey
	}
	b.mu.RLock()
	aead := b.aead
	kid := b.keyID
	b.mu.RUnlock()
	if aead == nil {
		return "", ErrMissingMasterKey
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	aad := []byte(namespace + ":" + fieldKey)
	sealed := aead.Seal(nonce, nonce, []byte(plaintext), aad)
	return fmt.Sprintf("%s%s:%s", prefix, kid, base64.RawURLEncoding.EncodeToString(sealed)), nil
}

// Reencrypt opens value using any key in the keyring and reseals it with the active key.
func (b *Box) Reencrypt(namespace, fieldKey, value string) (string, bool, error) {
	if value == "" || !IsEncrypted(value) {
		return value, false, nil
	}
	if b.IsSealedWithActive(value) {
		return value, false, nil
	}
	plain, err := b.Decrypt(namespace, fieldKey, value)
	if err != nil {
		return "", false, err
	}
	resealed, err := b.Encrypt(namespace, fieldKey, plain)
	if err != nil {
		return "", false, err
	}
	return resealed, true, nil
}

// Decrypt opens an authenticated envelope token bound to namespace+field AAD,
// consulting the token's embedded keyID first and falling back across historical keys in the ring.
func (b *Box) Decrypt(namespace, fieldKey, value string) (string, error) {
	if !IsEncrypted(value) {
		return value, nil
	}
	if b == nil {
		return "", ErrMissingMasterKey
	}
	rest := strings.TrimPrefix(value, prefix)
	kid, encoded, ok := strings.Cut(rest, ":")
	if !ok || encoded == "" {
		return "", ErrInvalidCiphertext
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	aad := []byte(namespace + ":" + fieldKey)

	b.mu.RLock()
	_, knownKid := b.ring[kid]
	hasKeyringDir := b.keyringDir != ""
	b.mu.RUnlock()

	reloaded := false
	if !knownKid && hasKeyringDir {
		b.reloadFromDisk()
		reloaded = true
	}

	tryOpen := func() (string, error) {
		b.mu.RLock()
		var candidates []cipher.AEAD
		if exact, hasExact := b.ring[kid]; hasExact && exact != nil {
			candidates = append(candidates, exact)
		} else if b.aead != nil && kid == b.keyID {
			candidates = append(candidates, b.aead)
		}
		for _, id := range b.order {
			if id != kid {
				if c := b.ring[id]; c != nil {
					candidates = append(candidates, c)
				}
			}
		}
		if len(candidates) == 0 && b.aead != nil {
			candidates = append(candidates, b.aead)
		}
		b.mu.RUnlock()

		if len(candidates) == 0 {
			return "", ErrMissingMasterKey
		}
		for _, c := range candidates {
			nsize := c.NonceSize()
			if len(raw) <= nsize {
				continue
			}
			if plain, openErr := c.Open(nil, raw[:nsize], raw[nsize:], aad); openErr == nil {
				return string(plain), nil
			}
		}
		return "", ErrInvalidCiphertext
	}

	plain, err := tryOpen()
	if err == nil {
		return plain, nil
	}
	if !reloaded && hasKeyringDir && b.reloadFromDisk() {
		return tryOpen()
	}
	return "", err
}
