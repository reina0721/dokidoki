package archive

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	yekazip "github.com/yeka/zip"
)

const (
	ManifestFilename = "manifest.json"
	SchemaVersion    = 1
	EncryptionLabel  = "AES-256"
)

// Entry represents one domain-exported file to package into the encrypted archive.
type Entry struct {
	SourceID string
	Filename string
	Data     []byte
}

// ManifestEntry describes one packaged file inside manifest.json.
type ManifestEntry struct {
	SourceID string `json:"sourceId"`
	Filename string `json:"filename"`
	Bytes    int    `json:"bytes"`
	SHA256   string `json:"sha256"`
}

// Manifest is written as manifest.json inside every exported AES-256 ZIP archive.
type Manifest struct {
	SchemaVersion int             `json:"schemaVersion"`
	ExportID      string          `json:"exportId"`
	AccountID     string          `json:"accountId"`
	GeneratedAt   string          `json:"generatedAt"`
	Encryption    string          `json:"encryption"`
	Files         []ManifestEntry `json:"files"`
}

// BuildEncryptedZIP creates a deterministic AES-256 encrypted ZIP archive containing manifest.json
// and every exported entry using github.com/yeka/zip.
func BuildEncryptedZIP(exportID, accountID string, generatedAt time.Time, password string, entries []Entry) ([]byte, error) {
	if exportID == "" || accountID == "" {
		return nil, errors.New("exportID and accountID are required")
	}
	if len(password) < 8 {
		return nil, errors.New("archive password must be at least 8 characters")
	}

	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(a, b Entry) int {
		if c := strings.Compare(a.Filename, b.Filename); c != 0 {
			return c
		}
		return strings.Compare(a.SourceID, b.SourceID)
	})

	seenFiles := map[string]bool{ManifestFilename: true}
	manifestFiles := make([]ManifestEntry, 0, len(sorted))
	for i := range sorted {
		cleanName, ok := sanitizeEntryFilename(sorted[i].Filename)
		if !ok {
			return nil, fmt.Errorf("invalid archive entry filename %q", sorted[i].Filename)
		}
		if seenFiles[cleanName] {
			return nil, fmt.Errorf("duplicate archive entry filename %q", cleanName)
		}
		seenFiles[cleanName] = true
		sorted[i].Filename = cleanName

		sum := sha256.Sum256(sorted[i].Data)
		manifestFiles = append(manifestFiles, ManifestEntry{
			SourceID: sorted[i].SourceID,
			Filename: cleanName,
			Bytes:    len(sorted[i].Data),
			SHA256:   hex.EncodeToString(sum[:]),
		})
	}

	manifest := Manifest{
		SchemaVersion: SchemaVersion,
		ExportID:      exportID,
		AccountID:     accountID,
		GeneratedAt:   generatedAt.UTC().Format(time.RFC3339),
		Encryption:    EncryptionLabel,
		Files:         manifestFiles,
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal archive manifest: %w", err)
	}

	var buf bytes.Buffer
	zw := yekazip.NewWriter(&buf)

	if err := writeEncryptedFile(zw, ManifestFilename, password, manifestBytes); err != nil {
		_ = zw.Close() // Closing aborted zip writer discards partial in-memory buffer safely.
		return nil, err
	}
	for _, entry := range sorted {
		if err := writeEncryptedFile(zw, entry.Filename, password, entry.Data); err != nil {
			_ = zw.Close() // Closing aborted zip writer discards partial in-memory buffer safely.
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("finalize encrypted zip: %w", err)
	}
	return buf.Bytes(), nil
}

func writeEncryptedFile(zw *yekazip.Writer, name, password string, data []byte) error {
	w, err := zw.Encrypt(name, password, yekazip.AES256Encryption)
	if err != nil {
		return fmt.Errorf("encrypt zip entry %q: %w", name, err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("write zip entry %q: %w", name, err)
	}
	return nil
}

func sanitizeEntryFilename(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 128 {
		return "", false
	}
	if strings.HasPrefix(trimmed, "/") || strings.ContainsAny(trimmed, "\\\x00\r\n") {
		return "", false
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	return cleaned, true
}
