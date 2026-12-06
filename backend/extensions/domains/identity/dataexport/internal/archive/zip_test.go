package archive

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"testing"
	"time"

	yekazip "github.com/yeka/zip"
)

func TestBuildEncryptedZIPDecryptAndVerify(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 30, 0, 0, time.UTC)
	const password = "StrongArchivePassword2026"
	entries := []Entry{
		{SourceID: "profile", Filename: "profile.json", Data: []byte(`{"username":"sakura"}`)},
		{SourceID: "compliance", Filename: "compliance.json", Data: []byte(`{"verified":true}`)},
	}

	rawZip, err := BuildEncryptedZIP("0194a1b2-0000-7000-8000-000000000500", "acc-500", now, password, entries)
	if err != nil {
		t.Fatalf("BuildEncryptedZIP: %v", err)
	}

	zr, err := yekazip.NewReader(bytes.NewReader(rawZip), int64(len(rawZip)))
	if err != nil {
		t.Fatalf("yeka/zip NewReader: %v", err)
	}
	if len(zr.File) != 3 {
		t.Fatalf("expected 3 zip entries (manifest + 2 sources), got %d", len(zr.File))
	}

	// Wrong password MUST fail decryption on every encrypted file.
	for _, f := range zr.File {
		if !f.IsEncrypted() {
			t.Fatalf("entry %q is not encrypted", f.Name)
		}
		f.SetPassword("WrongPassword999999")
		rc, openErr := f.Open()
		if openErr == nil {
			_, readErr := io.ReadAll(rc)
			_ = rc.Close() // Closing failed decryption test reader.
			if readErr == nil {
				t.Fatalf("entry %q decrypted with wrong password", f.Name)
			}
		}
	}

	// Correct password decrypts every entry accurately.
	decrypted := map[string][]byte{}
	for _, f := range zr.File {
		f.SetPassword(password)
		rc, openErr := f.Open()
		if openErr != nil {
			t.Fatalf("open %q with right password: %v", f.Name, openErr)
		}
		data, readErr := io.ReadAll(rc)
		if closeErr := rc.Close(); closeErr != nil {
			t.Fatalf("close %q: %v", f.Name, closeErr)
		}
		if readErr != nil {
			t.Fatalf("read %q: %v", f.Name, readErr)
		}
		decrypted[f.Name] = data
	}

	var manifest Manifest
	if err := json.Unmarshal(decrypted[ManifestFilename], &manifest); err != nil {
		t.Fatalf("decode manifest.json: %v", err)
	}
	if manifest.SchemaVersion != SchemaVersion || manifest.Encryption != EncryptionLabel || manifest.ExportID != "0194a1b2-0000-7000-8000-000000000500" || manifest.AccountID != "acc-500" {
		t.Fatalf("unexpected manifest header: %+v", manifest)
	}
	if len(manifest.Files) != 2 {
		t.Fatalf("expected 2 files in manifest, got %+v", manifest.Files)
	}
	for _, mf := range manifest.Files {
		gotBytes, ok := decrypted[mf.Filename]
		if !ok {
			t.Fatalf("manifest references missing entry %q", mf.Filename)
		}
		sum := sha256.Sum256(gotBytes)
		if mf.Bytes != len(gotBytes) || mf.SHA256 != hex.EncodeToString(sum[:]) {
			t.Fatalf("manifest digest mismatch for %q: %+v", mf.Filename, mf)
		}
	}
	if string(decrypted["profile.json"]) != `{"username":"sakura"}` || string(decrypted["compliance.json"]) != `{"verified":true}` {
		t.Fatalf("unexpected decrypted payloads: %q / %q", decrypted["profile.json"], decrypted["compliance.json"])
	}
}

func TestBuildEncryptedZIPValidation(t *testing.T) {
	now := time.Now().UTC()
	if _, err := BuildEncryptedZIP("exp-1", "acc-1", now, "short", nil); err == nil {
		t.Fatal("expected short password error")
	}
	if _, err := BuildEncryptedZIP("exp-1", "acc-1", now, "StrongPassword1234", []Entry{{SourceID: "bad", Filename: "../escape.json", Data: []byte("{}")}}); err == nil {
		t.Fatal("expected traversal filename rejection")
	}
	if _, err := BuildEncryptedZIP("exp-1", "acc-1", now, "StrongPassword1234", []Entry{{SourceID: "dup", Filename: "manifest.json", Data: []byte("{}")}}); err == nil {
		t.Fatal("expected manifest.json collision rejection")
	}
}
