package topology

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	BootstrapBeaconFile = "bootstrap.json"
	BeaconFormatVersion = 1
)

// BeaconPath returns the canonical path to the cross-process bootstrap beacon file.
func BeaconPath(dataDir string) string {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		dir = DefaultDataDir
	}
	return filepath.Join(dir, BootstrapBeaconFile)
}

// ReadBeacon loads <dataDir>/bootstrap.json if present so all 11 backend deliverables
// converge on the same remote or relocated control-plane ConfigStore across restarts.
func ReadBeacon(dataDir string) (storageport.BootstrapBeacon, bool, error) {
	p := BeaconPath(dataDir)
	raw, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return storageport.BootstrapBeacon{}, false, nil
	}
	if err != nil {
		return storageport.BootstrapBeacon{}, false, fmt.Errorf("read bootstrap beacon %q: %w", p, err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return storageport.BootstrapBeacon{}, false, nil
	}
	var b storageport.BootstrapBeacon
	if err := json.Unmarshal(trimmed, &b); err != nil {
		return storageport.BootstrapBeacon{}, false, fmt.Errorf("decode bootstrap beacon %q: %w", p, err)
	}
	if strings.TrimSpace(b.ControlEndpoint.Driver) == "" {
		return storageport.BootstrapBeacon{}, false, nil
	}
	return b, true, nil
}

// WriteBeaconAtomic persists b to <dataDir>/bootstrap.json with owner-only 0600 permissions.
func WriteBeaconAtomic(dataDir string, b storageport.BootstrapBeacon) error {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		dir = DefaultDataDir
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create bootstrap directory %q: %w", dir, err)
	}
	if b.Version <= 0 {
		b.Version = 1
	}
	encoded, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return fmt.Errorf("encode bootstrap beacon: %w", err)
	}
	encoded = append(encoded, '\n')

	tmp, err := os.CreateTemp(dir, ".bootstrap-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp bootstrap beacon: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		// Best-effort removal of uncommitted temp beacon file on error paths.
		_ = os.Remove(tmpPath)
	}

	if err := tmp.Chmod(0o600); err != nil {
		// Close temp file handle before removing it on Chmod failure.
		_ = tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(encoded); err != nil {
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
	finalPath := BeaconPath(dir)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		cleanup()
		return fmt.Errorf("rename bootstrap beacon %q: %w", finalPath, err)
	}
	return os.Chmod(finalPath, 0o600)
}
