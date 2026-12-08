package crypto

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestEnvelopeEncryptDecryptRoundTripAndAADBinding(t *testing.T) {
	box, err := NewBox("k2026", "super-secret-master-passphrase")
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}
	sealed, err := box.Encrypt("integrations.mail", "password", "s3cr3t-pass")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if !IsEncrypted(sealed) || strings.Contains(sealed, "s3cr3t-pass") {
		t.Fatalf("expected opaque encrypted token, got %q", sealed)
	}
	plain, err := box.Decrypt("integrations.mail", "password", sealed)
	if err != nil || plain != "s3cr3t-pass" {
		t.Fatalf("Decrypt failed: plain=%q err=%v", plain, err)
	}
	// Moving ciphertext to another namespace/field must fail AAD authentication.
	if _, err := box.Decrypt("other.ns", "password", sealed); !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext on AAD mismatch, got %v", err)
	}
}

func TestEnvelopeMissingMasterKeyFailsClosed(t *testing.T) {
	box, err := NewBox("", "")
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}
	if _, err := box.Encrypt("ns", "apiKey", "secret"); !errors.Is(err, ErrMissingMasterKey) {
		t.Fatalf("expected ErrMissingMasterKey, got %v", err)
	}
}

func TestLoadOrGenerateMasterKeyAtomicPermissionsAndIdempotency(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "nested", "data")
	k1, err := LoadOrGenerateMasterKey(dataDir)
	if err != nil {
		t.Fatalf("LoadOrGenerateMasterKey initial: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(k1)
	if err != nil || len(raw) != 32 {
		t.Fatalf("expected 32-byte base64 key, got len=%d err=%v", len(raw), err)
	}

	keyPath := filepath.Join(dataDir, "master.key")
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("stat master.key: %v", err)
	}
	// Windows enforces the service identity DACL in TestMasterKeyProtectedDACL.
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm != 0o600 {
		t.Fatalf("expected master.key mode 0600, got %04o", perm)
	}

	// Reload returns identical key.
	k2, err := LoadOrGenerateMasterKey(dataDir)
	if err != nil || k2 != k1 {
		t.Fatalf("expected identical key on reload: k1=%q k2=%q err=%v", k1, k2, err)
	}

	// No stray temp files remain.
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "master.key" {
		t.Fatalf("unexpected files in dataDir: %v", entries)
	}
}

func TestLoadOrGenerateMasterKeyConcurrentConvergence(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "concurrent")
	const workers = 8
	keys := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			keys[idx], errs[idx] = LoadOrGenerateMasterKey(dataDir)
		}(i)
	}
	close(start)
	wg.Wait()

	for i := range workers {
		if errs[i] != nil {
			t.Fatalf("worker %d error: %v", i, errs[i])
		}
		if keys[i] != keys[0] {
			t.Fatalf("worker %d observed divergent key: %q vs %q", i, keys[i], keys[0])
		}
	}
}

func TestLoadOrGenerateMasterKeyRejectsEmptyFile(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "master.key"), []byte("   \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrGenerateMasterKey(dataDir); err == nil {
		t.Fatal("expected error for empty master.key file")
	}
}
