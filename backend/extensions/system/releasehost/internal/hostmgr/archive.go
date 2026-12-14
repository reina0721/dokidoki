package hostmgr

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
)

// PersistedState is stored atomically at <UPDATE_ROOT_DIR>/state.json.
type PersistedState struct {
	Format              int                    `json:"format"`
	SupervisorHeartbeat time.Time              `json:"supervisorHeartbeat"`
	ActiveVersion       string                 `json:"activeVersion"`
	ActiveMinRollback   string                 `json:"activeMinRollback,omitempty"`
	PreviousVersion     string                 `json:"previousVersion,omitempty"`
	ManagedDaemons      []string               `json:"managedDaemons,omitempty"`
	Phase               release.LifecyclePhase `json:"phase"`
	PendingVersion      string                 `json:"pendingVersion,omitempty"`
	PendingOperationID  string                 `json:"pendingOperationId,omitempty"`
	LastTransitionAt    *time.Time             `json:"lastTransitionAt,omitempty"`
	LastRolledBackFrom  string                 `json:"lastRolledBackFrom,omitempty"`
	LastFailureReason   string                 `json:"lastFailureReason,omitempty"`
}

type indexProofEnvelope struct {
	Channel        string `json:"channel"`
	ResourceID     string `json:"resourceId"`
	ResourceDigest string `json:"resourceDigest"`
	RawIndex       []byte `json:"rawIndex"`
	DetachedSig    []byte `json:"detachedSig,omitempty"`
}

const (
	stateFormat            = 2
	legacyStateFormat      = 1
	generationRecordFile   = "generation.json"
	generationProofFile    = "index-proof.json"
	maxBundleFiles         = 32768
	maxBundleExpandedBytes = 1 << 30 // 1 GiB unpacked directory safety cap
	maxSingleBinaryBytes   = 512 << 20
)

func hostTarget() release.TargetPlatform {
	return release.TargetPlatform{OS: runtime.GOOS, Arch: runtime.GOARCH}
}

func readState(rootDir string) (PersistedState, error) {
	var st PersistedState
	data, err := os.ReadFile(filepath.Join(rootDir, "state.json"))
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil || (st.Format != stateFormat && st.Format != legacyStateFormat) {
		return PersistedState{}, errors.New("invalid state.json")
	}
	return st, nil
}

func writeAtomicJSON(dstPath string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close() // Closing failed temp file before deferred unlink releases the OS handle.
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close() // Closing failed temp file before deferred unlink releases the OS handle.
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, dstPath)
}

func appendOperationReceipt(rootDir string, receipt release.PhaseReceipt) error {
	if rootDir == "" || strings.TrimSpace(receipt.OperationID) == "" || !release.ValidComponentIdentifier(receipt.OperationID) {
		return nil
	}
	opsDir := filepath.Join(rootDir, "operations")
	if err := os.MkdirAll(opsDir, 0700); err != nil {
		return err
	}
	line, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	f, err := os.OpenFile(filepath.Join(opsDir, receipt.OperationID+".ndjson"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	_, wErr := f.Write(line)
	sErr := f.Sync()
	cErr := f.Close()
	return errors.Join(wErr, sErr, cErr)
}

func readOperationReceipts(rootDir, operationID string) ([]release.PhaseReceipt, error) {
	if rootDir == "" || !release.ValidComponentIdentifier(operationID) {
		return []release.PhaseReceipt{}, nil
	}
	p := filepath.Join(rootDir, "operations", operationID+".ndjson")
	f, err := os.Open(p)
	if errors.Is(err, os.ErrNotExist) {
		return []release.PhaseReceipt{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []release.PhaseReceipt
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), 512<<10)
	for scanner.Scan() {
		raw := bytes.TrimSpace(scanner.Bytes())
		if len(raw) == 0 {
			continue
		}
		var item release.PhaseReceipt
		if json.Unmarshal(raw, &item) == nil {
			out = append(out, item)
		}
	}
	if out == nil {
		return []release.PhaseReceipt{}, nil
	}
	return out, scanner.Err()
}

func verifyInstalledGeneration(genDir string, expectedVersion string, trusted []release.PublicKey, verifyHashes bool) (release.GenerationRecord, error) {
	tg := hostTarget()
	recBytes, err := os.ReadFile(filepath.Join(genDir, generationRecordFile))
	if err != nil {
		return release.GenerationRecord{}, err
	}
	var rec release.GenerationRecord
	if err := json.Unmarshal(recBytes, &rec); err != nil {
		return release.GenerationRecord{}, err
	}
	if err := release.ValidateGenerationRecord(rec, expectedVersion, tg); err != nil {
		return release.GenerationRecord{}, err
	}

	if len(trusted) > 0 {
		verified := false
		if rec.Signature != nil {
			if payload, cErr := release.CanonicalGenerationPayload(rec); cErr == nil {
				if _, vErr := release.VerifySignatureSet(trusted, payload, *rec.Signature); vErr == nil {
					verified = true
				}
			}
		}
		if !verified {
			proofBytes, pErr := os.ReadFile(filepath.Join(genDir, generationProofFile))
			if pErr != nil {
				return release.GenerationRecord{}, release.NewError(release.ErrUntrustedSignature, "missing generation cryptographic proof")
			}
			var proof indexProofEnvelope
			if json.Unmarshal(proofBytes, &proof) != nil || len(proof.RawIndex) == 0 {
				return release.GenerationRecord{}, release.NewError(release.ErrUntrustedSignature, "malformed generation cryptographic proof")
			}
			idx, parseErr := release.ParseAndValidateUpdateIndex(proof.RawIndex, proof.Channel, time.Time{}, 0, false)
			if parseErr != nil {
				return release.GenerationRecord{}, parseErr
			}
			if _, vErr := release.VerifyUpdateIndex(trusted, idx, proof.RawIndex, proof.DetachedSig); vErr != nil {
				return release.GenerationRecord{}, vErr
			}
			if !proofMatchesGeneration(idx, proof, rec) {
				return release.GenerationRecord{}, release.NewError(release.ErrUntrustedSignature, "generation binaries do not match signed update index proof")
			}
		}
	}

	for _, b := range rec.Binaries {
		binPath := filepath.Join(genDir, b.File)
		st, err := os.Lstat(binPath)
		if err != nil || !st.Mode().IsRegular() || st.Size() != b.Bytes {
			return release.GenerationRecord{}, fmt.Errorf("binary %s missing or size mismatch", b.File)
		}
		if verifyHashes {
			wantHex, ok := release.ParseSHA256Digest(b.SHA256)
			if !ok {
				return release.GenerationRecord{}, fmt.Errorf("binary %s invalid digest format", b.File)
			}
			gotHash, err := fileSHA256(binPath)
			if err != nil || gotHash != wantHex {
				return release.GenerationRecord{}, fmt.Errorf("binary %s SHA-256 mismatch", b.File)
			}
		}
	}
	return rec, nil
}

func proofMatchesGeneration(idx release.UpdateIndex, proof indexProofEnvelope, rec release.GenerationRecord) bool {
	ch, ok := idx.Channels[proof.Channel]
	if !ok {
		return false
	}
	for _, rel := range ch.Releases {
		relSV, errA := release.ParseSemVer(rel.Version)
		recSV, errB := release.ParseSemVer(rec.Version)
		if errA != nil || errB != nil || release.CompareSemVer(relSV, recSV) != 0 {
			continue
		}
		for _, res := range rel.Resources {
			if res.ID != proof.ResourceID {
				continue
			}
			resHex, okA := res.SHA256Hex()
			proofHex, okB := release.ParseSHA256Digest(proof.ResourceDigest)
			if !okA || !okB || resHex != proofHex {
				return false
			}
			if len(res.Extract.Binaries) > 0 {
				if len(res.Extract.Binaries) != len(rec.Binaries) {
					return false
				}
				byFile := make(map[string]string, len(res.Extract.Binaries))
				for _, b := range res.Extract.Binaries {
					h, _ := release.ParseSHA256Digest(b.SHA256)
					byFile[b.File] = h
				}
				for _, rb := range rec.Binaries {
					rh, _ := release.ParseSHA256Digest(rb.SHA256)
					if byFile[rb.File] != rh {
						return false
					}
				}
			}
			return true
		}
	}
	return false
}

func listCachedGenerations(rootDir string, trusted []release.PublicKey) []string {
	relRoot := filepath.Join(rootDir, "releases")
	entries, err := os.ReadDir(relRoot)
	if err != nil {
		return []string{}
	}
	var out []string
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		ver := entry.Name()
		if _, err := release.ParseSemVer(ver); err != nil {
			continue
		}
		if len(trusted) > 0 {
			if _, err := verifyInstalledGeneration(filepath.Join(relRoot, ver), ver, trusted, false); err != nil {
				continue
			}
		}
		out = append(out, ver)
	}
	slices.SortFunc(out, func(a, b string) int {
		av, _ := release.ParseSemVer(a)
		bv, _ := release.ParseSemVer(b)
		return -release.CompareSemVer(av, bv)
	})
	if out == nil {
		return []string{}
	}
	return out
}

func unpackGenerationResource(archivePath string, res release.ResourceSpec, dstDir string) ([]release.BinarySpec, error) {
	mode := res.Extract.Mode
	if mode == "" {
		if len(res.Extract.Binaries) > 0 {
			mode = "multi_binary"
		} else {
			mode = "single_file"
		}
	}

	if res.Format == "raw" {
		outName := defaultExecutableFilename(res.Component, res.Extract.Entry)
		dstPath := filepath.Join(dstDir, outName)
		src, err := os.Open(archivePath)
		if err != nil {
			return nil, err
		}
		defer src.Close()
		shaHex, written, err := copyExecutableWithDigest(dstPath, src, maxSingleBinaryBytes)
		if err != nil {
			return nil, err
		}
		wantHex, _ := res.SHA256Hex()
		if written != res.Size || shaHex != wantHex {
			return nil, release.NewError(release.ErrInvalidContract, "raw binary size or SHA-256 mismatch")
		}
		return []release.BinarySpec{
			{
				Command: res.Component,
				Profile: res.Match.Profile,
				File:    outName,
				Role:    "daemon",
				SHA256:  shaHex,
				Bytes:   written,
			},
		}, nil
	}

	switch mode {
	case "single_file":
		wantEntry := normalizeSlashEntry(res.Extract.Entry)
		if !release.SafeArchiveEntryPath(wantEntry) {
			return nil, release.NewError(release.ErrInvalidContract, "invalid single_file extract.entry")
		}
		outName := defaultExecutableFilename(res.Component, path.Base(wantEntry))
		var extracted *release.BinarySpec
		err := iterateArchiveEntries(archivePath, res.Format, func(entryName string, isDir bool, r io.Reader) error {
			if isDir || normalizeSlashEntry(entryName) != wantEntry {
				return nil
			}
			if extracted != nil {
				return release.NewError(release.ErrInvalidContract, "duplicate matching entry in archive")
			}
			shaHex, written, wErr := copyExecutableWithDigest(filepath.Join(dstDir, outName), r, maxSingleBinaryBytes)
			if wErr != nil {
				return wErr
			}
			extracted = &release.BinarySpec{
				Command: res.Component,
				Profile: res.Match.Profile,
				File:    outName,
				Entry:   wantEntry,
				Role:    "daemon",
				SHA256:  shaHex,
				Bytes:   written,
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if extracted == nil {
			return nil, release.NewError(release.ErrInvalidContract, "declared extract.entry not found in archive")
		}
		return []release.BinarySpec{*extracted}, nil

	case "multi_binary":
		expectedByEntry := make(map[string]release.BinarySpec, len(res.Extract.Binaries))
		for _, b := range res.Extract.Binaries {
			entryKey := b.Entry
			if entryKey == "" {
				entryKey = b.File
			}
			expectedByEntry[normalizeSlashEntry(entryKey)] = b
		}
		seen := make(map[string]bool, len(expectedByEntry))
		err := iterateArchiveEntries(archivePath, res.Format, func(entryName string, isDir bool, r io.Reader) error {
			if isDir {
				return nil
			}
			norm := normalizeSlashEntry(entryName)
			spec, ok := expectedByEntry[norm]
			if !ok {
				return nil
			}
			if seen[norm] {
				return release.NewError(release.ErrInvalidContract, "duplicate binary entry in archive")
			}
			wantHex, ok := release.ParseSHA256Digest(spec.SHA256)
			if !ok {
				return release.NewError(release.ErrInvalidContract, "invalid binary digest in resource spec")
			}
			shaHex, written, wErr := copyExecutableWithDigest(filepath.Join(dstDir, spec.File), r, spec.Bytes)
			if wErr != nil {
				return wErr
			}
			if written != spec.Bytes || shaHex != wantHex {
				return release.NewError(release.ErrInvalidContract, "extracted binary size or SHA-256 mismatch")
			}
			seen[norm] = true
			return nil
		})
		if err != nil {
			return nil, err
		}
		if len(seen) != len(expectedByEntry) {
			return nil, release.NewError(release.ErrInvalidContract, "archive omitted one or more declared binaries")
		}
		return slices.Clone(res.Extract.Binaries), nil

	default:
		return nil, release.NewError(release.ErrInvalidContract, "unsupported generation extract mode")
	}
}

func unpackDirectoryBundle(archivePath string, format string, stripComponents int, dstDir string) error {
	var fileCount int
	var totalWritten int64

	return iterateArchiveEntries(archivePath, format, func(entryName string, isDir bool, r io.Reader) error {
		cleaned := stripEntryComponents(entryName, stripComponents)
		if cleaned == "" {
			return nil
		}
		if !release.SafeArchiveEntryPath(cleaned) {
			return release.NewError(release.ErrInvalidContract, "unsafe path in directory bundle archive")
		}
		targetPath := filepath.Join(dstDir, filepath.FromSlash(cleaned))
		relCheck, relErr := filepath.Rel(dstDir, targetPath)
		if relErr != nil || strings.HasPrefix(relCheck, "..") {
			return release.NewError(release.ErrInvalidContract, "bundle entry escaped destination directory")
		}
		if isDir {
			return os.MkdirAll(targetPath, 0755)
		}
		fileCount++
		if fileCount > maxBundleFiles {
			return release.NewError(release.ErrInvalidContract, "directory bundle exceeded maximum file count")
		}
		if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
			return err
		}
		remain := maxBundleExpandedBytes - totalWritten
		if remain <= 0 {
			return release.NewError(release.ErrInvalidContract, "directory bundle exceeded unpacked byte ceiling")
		}
		out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		written, copyErr := io.Copy(out, io.LimitReader(r, remain+1))
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil {
			return release.NewError(release.ErrInvalidContract, "failed writing extracted bundle file")
		}
		totalWritten += written
		if totalWritten > maxBundleExpandedBytes {
			return release.NewError(release.ErrInvalidContract, "directory bundle exceeded unpacked byte ceiling")
		}
		return nil
	})
}

func iterateArchiveEntries(archivePath, format string, visit func(name string, isDir bool, r io.Reader) error) error {
	switch format {
	case "tar.gz":
		f, err := os.Open(archivePath)
		if err != nil {
			return err
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			return release.NewError(release.ErrInvalidContract, "corrupt gzip stream")
		}
		defer gz.Close()
		return iterateTarReader(tar.NewReader(gz), visit)

	case "tar.zst":
		f, err := os.Open(archivePath)
		if err != nil {
			return err
		}
		defer f.Close()
		zr, err := zstd.NewReader(f)
		if err != nil {
			return release.NewError(release.ErrInvalidContract, "corrupt zstd stream")
		}
		defer zr.Close()
		return iterateTarReader(tar.NewReader(zr), visit)

	case "zip":
		zr, err := zip.OpenReader(archivePath)
		if err != nil {
			return release.NewError(release.ErrInvalidContract, "corrupt zip archive")
		}
		defer zr.Close()
		for _, zf := range zr.File {
			mode := zf.Mode()
			if mode&os.ModeSymlink != 0 {
				return release.NewError(release.ErrInvalidContract, "symlink entry forbidden in zip archive")
			}
			if mode.IsDir() {
				if err := visit(zf.Name, true, nil); err != nil {
					return err
				}
				continue
			}
			if !mode.IsRegular() {
				return release.NewError(release.ErrInvalidContract, "non-regular entry forbidden in zip archive")
			}
			rc, err := zf.Open()
			if err != nil {
				return release.NewError(release.ErrInvalidContract, "failed opening zip entry")
			}
			vErr := visit(zf.Name, false, rc)
			_ = rc.Close() // Entry stream was read; close releases decompressor state before advancing.
			if vErr != nil {
				return vErr
			}
		}
		return nil

	default:
		return release.NewError(release.ErrInvalidContract, "unsupported archive format")
	}
}

func iterateTarReader(tr *tar.Reader, visit func(name string, isDir bool, r io.Reader) error) error {
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return release.NewError(release.ErrInvalidContract, "corrupt tar stream")
		}
		switch hdr.Typeflag {
		case tar.TypeXGlobalHeader, tar.TypeXHeader:
			continue
		case tar.TypeDir:
			if err := visit(hdr.Name, true, nil); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := visit(hdr.Name, false, tr); err != nil {
				return err
			}
		default:
			return release.NewError(release.ErrInvalidContract, "symlink or special device entry forbidden in tar archive")
		}
	}
}

func copyExecutableWithDigest(dstPath string, r io.Reader, maxBytes int64) (string, int64, error) {
	if maxBytes <= 0 {
		maxBytes = maxSingleBinaryBytes
	}
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		return "", 0, err
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(out, hasher), io.LimitReader(r, maxBytes+1))
	syncErr := out.Sync()
	closeErr := out.Close()
	if copyErr != nil || syncErr != nil || closeErr != nil {
		return "", 0, release.NewError(release.ErrInvalidContract, "failed writing extracted executable")
	}
	if written <= 0 || written > maxBytes {
		return "", 0, release.NewError(release.ErrInvalidContract, "extracted executable size out of bounds")
	}
	return hex.EncodeToString(hasher.Sum(nil)), written, nil
}

func defaultExecutableFilename(component string, preferred string) string {
	base := strings.TrimSpace(preferred)
	if base != "" && release.SafeFlatFilename(base) {
		if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(base), ".exe") {
			return base + ".exe"
		}
		return base
	}
	name := strings.TrimSpace(component)
	if !release.ValidComponentIdentifier(name) {
		name = "server"
	}
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func normalizeSlashEntry(p string) string {
	s := strings.TrimSpace(strings.ReplaceAll(p, `\`, "/"))
	s = strings.TrimPrefix(s, "./")
	return strings.Trim(s, "/")
}

func stripEntryComponents(raw string, strip int) string {
	norm := normalizeSlashEntry(raw)
	if norm == "" {
		return ""
	}
	if strip <= 0 {
		return norm
	}
	parts := strings.Split(norm, "/")
	if len(parts) <= strip {
		return ""
	}
	return strings.Join(parts[strip:], "/")
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func pruneGenerations(rootDir string, keep int, active, previous string) {
	pruneVersionedSubdirs(filepath.Join(rootDir, "releases"), keep, active, previous)
}

func pruneVersionedSubdirs(baseDir string, keep int, active, previous string) {
	if keep < 1 {
		keep = 1
	}
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return
	}
	var versions []string
	for _, entry := range entries {
		if entry.IsDir() {
			if _, err := release.ParseSemVer(entry.Name()); err == nil {
				versions = append(versions, entry.Name())
			}
		}
	}
	slices.SortFunc(versions, func(a, b string) int {
		av, _ := release.ParseSemVer(a)
		bv, _ := release.ParseSemVer(b)
		return -release.CompareSemVer(av, bv)
	})
	kept := 0
	for _, v := range versions {
		if v == active || v == previous {
			continue
		}
		if kept < keep {
			kept++
			continue
		}
		// Best-effort retention pruning: active and previous generations remain intact even if an old directory is temporarily busy.
		_ = os.RemoveAll(filepath.Join(baseDir, v))
	}
}
