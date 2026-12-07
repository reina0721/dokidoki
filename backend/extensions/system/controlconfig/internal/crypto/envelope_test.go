package crypto

import (
	"errors"
	"strings"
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
