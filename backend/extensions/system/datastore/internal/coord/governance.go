package coord

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

var _ storageport.DataStoreGovernance = (*Coordinator)(nil)

// NodeHealthStatuses reports EWMA latency, error rate, call count, and cordon state for all tracked datastore nodes.
func (c *Coordinator) NodeHealthStatuses() []storageport.NodeHealthView {
	if c.health == nil {
		return nil
	}
	return c.health.snapshot(c.now().UnixMilli())
}

// SetNodeCordon toggles manual traffic isolation on a datastore node.
func (c *Coordinator) SetNodeCordon(storeID string, cordoned bool) (storageport.NodeHealthView, bool) {
	id := strings.TrimSpace(storeID)
	if id == "" || c.health == nil {
		return storageport.NodeHealthView{}, false
	}
	top := c.router.Snapshot()
	ep, ok := top.Stores[id]
	if !ok {
		return storageport.NodeHealthView{}, false
	}
	if !storageport.IsDataStoreKind(ep.Kind) {
		return storageport.NodeHealthView{}, false
	}
	return c.health.setManualCordon(id, ep, cordoned, c.now().UnixMilli()), true
}

// ControlMigration applies pause, resume, cancel, throttle updates, or short-window rollback to a migration.
func (c *Coordinator) ControlMigration(
	ctx context.Context,
	id string,
	action storageport.MigrationAction,
	throttleBps int64,
	actor string,
	onRollback func(ctx context.Context, mig storageport.MigrationStatus) error,
) (storageport.MigrationStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	trimmedID := strings.TrimSpace(id)
	m := c.migrator
	m.mu.Lock()
	st, exists := m.history[trimmedID]
	ctrl := m.controls[trimmedID]
	m.mu.Unlock()
	if !exists {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: migration %q not found", storageport.ErrInvalidStorageState, trimmedID)
	}

	nowMs := c.now().UnixMilli()
	if throttleBps >= 0 && ctrl != nil && (action == "" || action == storageport.MigrationResume || action == storageport.MigrationPause) {
		ctrl.setThrottle(throttleBps)
		st.ThrottleBytesPerSec = throttleBps
	}

	switch action {
	case storageport.MigrationPause:
		if ctrl == nil {
			return st, fmt.Errorf("%w: migration %q is no longer running", storageport.ErrInvalidStorageState, trimmedID)
		}
		ctrl.paused.Store(true)
		st.State = "paused"
		st.UpdatedAt = nowMs
		m.saveStatus(st)
		return st, nil

	case storageport.MigrationResume:
		if ctrl == nil {
			return st, fmt.Errorf("%w: migration %q is no longer running", storageport.ErrInvalidStorageState, trimmedID)
		}
		ctrl.paused.Store(false)
		select {
		case ctrl.resumeCh <- struct{}{}:
		default:
		}
		st.State = "copying"
		st.UpdatedAt = nowMs
		m.saveStatus(st)
		return st, nil

	case storageport.MigrationCancel:
		if ctrl == nil {
			return st, fmt.Errorf("%w: migration %q cannot be canceled in state %q", storageport.ErrInvalidStorageState, trimmedID, st.State)
		}
		ctrl.canceled.Store(true)
		ctrl.paused.Store(false)
		select {
		case ctrl.resumeCh <- struct{}{}:
		default:
		}
		st.State = "canceled"
		st.UpdatedAt = nowMs
		m.saveStatus(st)
		return st, nil

	case storageport.MigrationRollback:
		return c.RollbackMigrationFenced(ctx, trimmedID, actor, "rollback-"+trimmedID, c.defaultRouterWriteFreezeHook(), onRollback)

	default:
		if throttleBps >= 0 && ctrl != nil {
			st.UpdatedAt = nowMs
			m.saveStatus(st)
			return st, nil
		}
		return st, fmt.Errorf("%w: unsupported migration control action %q", storageport.ErrInvalidStorageState, action)
	}
}

func (c *Coordinator) defaultRouterWriteFreezeHook() func(ctx context.Context, freeze storageport.WriteFreeze) (func(context.Context), error) {
	return func(ctx context.Context, freeze storageport.WriteFreeze) (func(context.Context), error) {
		if strings.TrimSpace(freeze.Token) == "" {
			freeze.Token = "wfreeze-" + datastoreport.NewID()
		}
		if freeze.ExpiresAt <= 0 {
			freeze.ExpiresAt = c.now().Add(2 * time.Minute).UnixMilli()
		}
		if err := c.AwaitWriteDrain(ctx, freeze); err != nil {
			return nil, err
		}
		return func(unfreezeCtx context.Context) {
			if unfreezeCtx == nil || unfreezeCtx.Err() != nil {
				unfreezeCtx = context.Background()
			}
			_ = c.applyWriteFreeze(unfreezeCtx, storageport.WriteFreeze{})
		}, nil
	}
}

// AwaitWriteDrain synchronously enforces freeze on local scopes and waits for all in-flight
// local writes and transactions bound to freeze.SourceStoreID to finish cleanly.
func (c *Coordinator) AwaitWriteDrain(ctx context.Context, freeze storageport.WriteFreeze) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := c.applyWriteFreeze(ctx, freeze); err != nil {
		return err
	}
	srcID := strings.TrimSpace(freeze.SourceStoreID)
	if srcID == "" {
		return nil
	}
	srcPrimaryID := srcID
	if c.router != nil {
		if rp, ok := c.router.Snapshot().ResolvePool(srcID); ok && rp.Primary.ID != "" {
			srcPrimaryID = rp.Primary.ID
		}
	}
	c.mu.RLock()
	slots := make([]*scopeSlot, 0, len(c.slots))
	for _, owner := range slices.Sorted(maps.Keys(c.slots)) {
		slots = append(slots, c.slots[owner])
	}
	c.mu.RUnlock()

	for _, slot := range slots {
		if slot.freezeCount.Load() > 0 {
			continue
		}
		for slot.inFlightW.Load() > 0 {
			g := slot.active.Load()
			if g == nil || (g.endpoint.ID != srcPrimaryID && g.poolSpec.PoolID != srcID) {
				break
			}
			select {
			case <-slot.writeZeroCh:
			case <-time.After(5 * time.Millisecond):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return nil
}

// RollbackMigrationFenced executes a reverse-sync migration rollback guarded by an explicit
// cluster migration fence ID and cross-process write-freeze hook supplied by system.storage.
func (c *Coordinator) RollbackMigrationFenced(
	ctx context.Context,
	id, actor, clusterFenceID string,
	onFreeze func(ctx context.Context, freeze storageport.WriteFreeze) (func(context.Context), error),
	onRollback func(ctx context.Context, mig storageport.MigrationStatus) error,
) (storageport.MigrationStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	trimmedID := strings.TrimSpace(id)
	m := c.migrator
	m.mu.Lock()
	st, exists := m.history[trimmedID]
	m.mu.Unlock()
	if !exists {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: migration %q not found", storageport.ErrInvalidStorageState, trimmedID)
	}
	nowMs := c.now().UnixMilli()
	if st.State != "completed" || !st.CanRollback || (st.RollbackDeadline > 0 && nowMs > st.RollbackDeadline) {
		return st, fmt.Errorf("%w: migration %q rollback window has expired or is unavailable", storageport.ErrInvalidStorageState, trimmedID)
	}
	if onRollback == nil {
		return st, fmt.Errorf("%w: rollback topology callback unavailable", storageport.ErrInvalidStorageState)
	}
	if onFreeze == nil {
		onFreeze = c.defaultRouterWriteFreezeHook()
	}
	revReq := storageport.MigrationRequest{
		ScopeKind:      st.ScopeKind,
		Target:         st.Target,
		TargetStoreID:  st.SourceStoreID,
		CopyOnly:       false,
		ClusterFenceID: strings.TrimSpace(clusterFenceID),
		OnFreeze:       onFreeze,
	}
	if _, err := m.ExecuteMigration(ctx, revReq, st.TargetStoreID, actor, func(cutCtx context.Context) error {
		return onRollback(cutCtx, st)
	}); err != nil {
		return st, err
	}
	st.State = "rolled_back"
	st.CanRollback = false
	st.UpdatedAt = c.now().UnixMilli()
	m.saveStatus(st)
	return st, nil
}

type datastoreBackupManifest struct {
	Version     int                         `json:"version"`
	CreatedAt   int64                       `json:"createdAt"`
	Stores      []string                    `json:"stores"`
	Collections []collectionArchiveManifest `json:"collections"`
	Sequences   []sequenceArchiveEntry      `json:"sequences,omitempty"`
}

type collectionArchiveManifest struct {
	Owner      string `json:"owner"`
	StoreID    string `json:"storeId"`
	Collection string `json:"collection"`
	File       string `json:"file"`
	Documents  int64  `json:"documents"`
	SHA256     string `json:"sha256"`
}

type sequenceArchiveEntry struct {
	Owner string `json:"owner"`
	Key   string `json:"key"`
	Value int64  `json:"value"`
}

type archivedRawDoc struct {
	ID        string                 `json:"id"`
	Doc       datastoreport.Document `json:"doc"`
	ExpiresAt *time.Time             `json:"expiresAt,omitempty"`
}

// ExportPanoramicDatastores exports crash-safe native SQLite snapshots (where supported) plus
// zstd-compressed canonical JSONL streams for every active collection and sequence high-water mark.
func (c *Coordinator) ExportPanoramicDatastores(ctx context.Context, destDir string) ([]string, int, int64, error) {
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return nil, 0, 0, err
	}

	c.mu.RLock()
	slotByOwner := maps.Clone(c.slots)
	c.mu.RUnlock()

	storeSeen := map[string]bool{}
	nativeExported := map[string]bool{}
	var manifest datastoreBackupManifest
	manifest.Version = 1
	manifest.CreatedAt = c.now().UnixMilli()

	colSeen := map[string]bool{}
	var totalDocs int64
	for _, sc := range c.schemaList() {
		owner := scopeOwner(sc.Scope)
		slot := slotByOwner[owner]
		if slot == nil {
			continue
		}
		gen, err := slot.acquire()
		if err != nil {
			if errors.Is(err, datastoreport.ErrUnavailable) {
				continue
			}
			return nil, 0, 0, err
		}

		storeID := gen.endpoint.ID
		if storeID != "" && !storeSeen[storeID] {
			storeSeen[storeID] = true
			manifest.Stores = append(manifest.Stores, storeID)
		}
		if snap, ok := gen.backend.(datastoreport.OnlineSnapshotter); ok && storeID != "" && !nativeExported[storeID] {
			nativeExported[storeID] = true
			snapPath := filepath.Join(destDir, "native-"+sanitizeArchiveName(storeID)+".sqlite")
			_ = snap.ExportSnapshot(ctx, snapPath)
		}

		if len(sc.Spec.SequencePrefixes) > 0 {
			_ = scanSequences(ctx, gen.backend, owner, sc.Spec.SequencePrefixes, func(key string, val int64) error {
				manifest.Sequences = append(manifest.Sequences, sequenceArchiveEntry{
					Owner: owner,
					Key:   key,
					Value: val,
				})
				return nil
			})
		}

		for _, colSpec := range sc.Spec.Collections {
			if colSeen[colSpec.Name] {
				continue
			}
			colSeen[colSpec.Name] = true
			relFile := fmt.Sprintf("col-%s.jsonl.zst", sanitizeArchiveName(colSpec.Name))
			fullPath := filepath.Join(destDir, relFile)
			docCount, sumHex, exportErr := exportCollectionZstd(ctx, gen.backend, colSpec.Name, fullPath)
			if exportErr != nil {
				gen.release()
				return nil, 0, 0, fmt.Errorf("export collection %q: %w", colSpec.Name, exportErr)
			}
			totalDocs += docCount
			manifest.Collections = append(manifest.Collections, collectionArchiveManifest{
				Owner:      owner,
				StoreID:    storeID,
				Collection: colSpec.Name,
				File:       relFile,
				Documents:  docCount,
				SHA256:     sumHex,
			})
		}
		gen.release()
	}

	slices.Sort(manifest.Stores)
	rawManifest, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, 0, 0, err
	}
	if err := os.WriteFile(filepath.Join(destDir, "datastores-manifest.json"), rawManifest, 0o600); err != nil {
		return nil, 0, 0, err
	}
	return manifest.Stores, len(manifest.Collections), totalDocs, nil
}

func exportCollectionZstd(ctx context.Context, backend datastoreport.Backend, collection, destPath string) (int64, string, error) {
	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, "", err
	}
	hasher := sha256.New()
	mw := io.MultiWriter(f, hasher)
	zw, err := zstd.NewWriter(mw)
	if err != nil {
		// Close newly opened output file before returning zstd initialization error.
		_ = f.Close()
		return 0, "", err
	}

	var count int64
	scanErr := backend.ScanCollection(ctx, collection, 256, func(batch []datastoreport.RawDoc) error {
		for _, item := range batch {
			line, mErr := json.Marshal(archivedRawDoc{
				ID:        item.ID,
				Doc:       item.Doc,
				ExpiresAt: item.ExpiresAt,
			})
			if mErr != nil {
				return mErr
			}
			if _, wErr := zw.Write(append(line, '\n')); wErr != nil {
				return wErr
			}
			count++
		}
		return nil
	})
	closeZErr := zw.Close()
	closeFErr := f.Close()
	if err := errors.Join(scanErr, closeZErr, closeFErr); err != nil {
		return 0, "", err
	}
	return count, hex.EncodeToString(hasher.Sum(nil)), nil
}

// VerifyPanoramicDatastores validates SHA-256 digests and zstd stream readability for every archived collection.
func (c *Coordinator) VerifyPanoramicDatastores(ctx context.Context, srcDir string) error {
	raw, err := os.ReadFile(filepath.Join(srcDir, "datastores-manifest.json"))
	if err != nil {
		return fmt.Errorf("read datastores-manifest.json: %w", err)
	}
	var manifest datastoreBackupManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return fmt.Errorf("decode datastores-manifest.json: %w", err)
	}
	for _, entry := range manifest.Collections {
		if err := ctx.Err(); err != nil {
			return err
		}
		fullPath := filepath.Join(srcDir, filepath.Base(entry.File))
		f, err := os.Open(fullPath)
		if err != nil {
			return fmt.Errorf("open archive %s: %w", entry.File, err)
		}
		hasher := sha256.New()
		if _, err := io.Copy(hasher, f); err != nil {
			// Close read-only archive handle on read failure.
			_ = f.Close()
			return err
		}
		// Read-only checksum pass finished; close error on read-only file is non-actionable.
		_ = f.Close()
		if got := hex.EncodeToString(hasher.Sum(nil)); got != entry.SHA256 {
			return fmt.Errorf("checksum mismatch for %s: got %s want %s", entry.File, got, entry.SHA256)
		}
		f2, err := os.Open(fullPath)
		if err != nil {
			return err
		}
		zr, zErr := zstd.NewReader(f2)
		if zErr != nil {
			// Close read-only archive handle on zstd reader initialization failure.
			_ = f2.Close()
			return zErr
		}
		var lines int64
		sc := bufio.NewScanner(zr)
		sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
		for sc.Scan() {
			if len(bytesTrimSpace(sc.Bytes())) > 0 {
				lines++
			}
		}
		scErr := sc.Err()
		zr.Close()
		// Read-only decompression verification pass finished; close error is non-actionable.
		_ = f2.Close()
		if scErr != nil {
			return scErr
		}
		if lines != entry.Documents {
			return fmt.Errorf("document count mismatch for %s: got %d want %d", entry.Collection, lines, entry.Documents)
		}
	}
	return nil
}

// RestorePanoramicDatastores verifies and restores archived collection documents and sequences into active stores.
func (c *Coordinator) RestorePanoramicDatastores(ctx context.Context, srcDir string) error {
	if err := c.VerifyPanoramicDatastores(ctx, srcDir); err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(srcDir, "datastores-manifest.json"))
	if err != nil {
		return err
	}
	var manifest datastoreBackupManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return err
	}

	c.mu.RLock()
	slotByOwner := maps.Clone(c.slots)
	c.mu.RUnlock()

	for _, entry := range manifest.Collections {
		slot := slotByOwner[entry.Owner]
		if slot == nil {
			slot = slotByOwner["system.datastore"]
		}
		if slot == nil {
			continue
		}
		fullPath := filepath.Join(srcDir, filepath.Base(entry.File))
		if err := importCollectionZstd(ctx, slot.proxy, entry.Collection, fullPath); err != nil {
			return fmt.Errorf("restore collection %q: %w", entry.Collection, err)
		}
	}
	for _, seq := range manifest.Sequences {
		if slot := slotByOwner[seq.Owner]; slot != nil && seq.Value > 0 {
			if _, err := slot.proxy.EnsureSequenceAtLeast(ctx, seq.Key, seq.Value); err != nil {
				return fmt.Errorf("restore sequence %q: %w", seq.Key, err)
			}
		}
	}
	return nil
}

func importCollectionZstd(ctx context.Context, st datastoreport.Store, collection, srcPath string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := zstd.NewReader(f)
	if err != nil {
		return err
	}
	defer zr.Close()

	if _, err := st.Collection(collection).DeleteMany(ctx, datastoreport.All()); err != nil {
		return fmt.Errorf("clear target collection %q before restore: %w", collection, err)
	}

	sc := bufio.NewScanner(zr)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	batch := make([]datastoreport.RawDoc, 0, 256)
	for sc.Scan() {
		line := bytesTrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var item archivedRawDoc
		if err := json.Unmarshal(line, &item); err != nil {
			return err
		}
		batch = append(batch, datastoreport.RawDoc{
			ID:        item.ID,
			Doc:       item.Doc,
			ExpiresAt: item.ExpiresAt,
		})
		if len(batch) >= 256 {
			if err := st.UpsertRawBatch(ctx, collection, batch); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if len(batch) > 0 {
		return st.UpsertRawBatch(ctx, collection, batch)
	}
	return nil
}

// CloneToEndpoint clones schemas and (for sliced/full modes) data from active datastores into
// req.TargetEndpoint with optional streaming PII anonymization.
func (c *Coordinator) CloneToEndpoint(ctx context.Context, req storageport.CloneRequest) (int, int64, int64, error) {
	plugin, ok := c.drivers.Lookup(req.TargetEndpoint.Driver)
	if !ok {
		return 0, 0, 0, fmt.Errorf("%w: unregistered target driver %q", storageport.ErrEngineIncompatible, req.TargetEndpoint.Driver)
	}
	targetBackend, err := plugin.Open(ctx, req.TargetEndpoint.Clone())
	if err != nil {
		return 0, 0, 0, fmt.Errorf("open clone target: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), c.closeTimeout)
		defer cancel()
		// Ephemeral clone target connection is closed once cloning finishes.
		_ = targetBackend.Close(closeCtx)
	}()
	if err := targetBackend.Ping(ctx); err != nil {
		return 0, 0, 0, fmt.Errorf("ping clone target: %w", err)
	}

	c.mu.RLock()
	slotByOwner := maps.Clone(c.slots)
	c.mu.RUnlock()

	mode := req.Mode
	if mode == "" {
		mode = storageport.CloneSliced
	}
	sliceDays := req.SliceDays
	if sliceDays <= 0 {
		sliceDays = 30
	}
	samplePct := req.SamplePercent
	if samplePct <= 0 || samplePct > 100 {
		samplePct = 100
	}
	cutoffMs := c.now().Add(-time.Duration(sliceDays) * 24 * time.Hour).UnixMilli()

	colSeen := map[string]bool{}
	clonedCols := 0
	var clonedDocs int64
	var anonymized int64

	for _, sc := range c.schemaList() {
		owner := scopeOwner(sc.Scope)
		slot := slotByOwner[owner]
		for _, colSpec := range sc.Spec.Collections {
			if colSeen[colSpec.Name] {
				continue
			}
			colSeen[colSpec.Name] = true
			if err := targetBackend.EnsureCollection(ctx, colSpec); err != nil {
				return clonedCols, clonedDocs, anonymized, fmt.Errorf("prepare clone collection %q: %w", colSpec.Name, err)
			}
			clonedCols++
			if mode == storageport.CloneSkeleton || slot == nil {
				continue
			}
			gen, acqErr := slot.acquire()
			if acqErr != nil {
				continue
			}
			scanErr := gen.backend.ScanCollection(ctx, colSpec.Name, 256, func(batch []datastoreport.RawDoc) error {
				outBatch := make([]datastoreport.RawDoc, 0, len(batch))
				for _, item := range batch {
					if mode == storageport.CloneSliced && !shouldIncludeSlicedDoc(colSpec.Name, item, cutoffMs, samplePct) {
						continue
					}
					docCopy := datastoreport.CloneDoc(item.Doc)
					if req.SanitizePII {
						if anonymizeDocumentPII(docCopy, item.ID) > 0 {
							anonymized++
						}
					}
					outBatch = append(outBatch, datastoreport.RawDoc{
						ID:        item.ID,
						Doc:       docCopy,
						ExpiresAt: item.ExpiresAt,
					})
				}
				if len(outBatch) == 0 {
					return nil
				}
				if uErr := targetBackend.UpsertRawBatch(ctx, colSpec.Name, outBatch); uErr != nil {
					return uErr
				}
				clonedDocs += int64(len(outBatch))
				return nil
			})
			gen.release()
			if scanErr != nil {
				return clonedCols, clonedDocs, anonymized, scanErr
			}
		}
	}
	return clonedCols, clonedDocs, anonymized, nil
}

func shouldIncludeSlicedDoc(colName string, item datastoreport.RawDoc, cutoffMs int64, samplePct int) bool {
	// Always retain RBAC roles, system config, tags, and taxonomy metadata in sliced clones.
	lower := strings.ToLower(colName)
	if strings.Contains(lower, "role") || strings.Contains(lower, "config") || strings.Contains(lower, "tag") {
		return true
	}
	if samplePct < 100 {
		h := fnv.New32a()
		_, _ = h.Write([]byte(item.ID))
		if int(h.Sum32()%100) >= samplePct {
			return false
		}
	}
	for _, tsKey := range []string{"createdAt", "created_at", "updatedAt", "updated_at", "uploadedAt"} {
		if raw, ok := item.Doc[tsKey]; ok {
			if ms, valid := toEpochMillis(raw); valid && ms > 0 {
				return ms >= cutoffMs
			}
		}
	}
	return true
}

func toEpochMillis(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case int:
		return int64(n), true
	case time.Time:
		return n.UnixMilli(), true
	case string:
		if t, err := time.Parse(time.RFC3339, n); err == nil {
			return t.UnixMilli(), true
		}
	}
	return 0, false
}

// anonymizeDocumentPII deterministically masks credentials, tokens, emails, phones, IPs, and real-name PII.
func anonymizeDocumentPII(doc map[string]any, recordID string) int {
	if doc == nil {
		return 0
	}
	h := sha256.Sum256([]byte("dokidoki-clone-salt:" + recordID))
	tag := hex.EncodeToString(h[:4])
	changed := 0
	for k, val := range doc {
		lk := strings.ToLower(k)
		switch {
		case strings.Contains(lk, "email"):
			if s, ok := val.(string); ok && s != "" {
				doc[k] = "user-" + tag + "@sandbox.invalid"
				changed++
			}
		case strings.Contains(lk, "phone") || strings.Contains(lk, "mobile"):
			if s, ok := val.(string); ok && s != "" {
				doc[k] = "+00000" + tag
				changed++
			}
		case lk == "ip" || strings.HasSuffix(lk, "ip") || strings.HasSuffix(lk, "_ip"):
			if s, ok := val.(string); ok && s != "" {
				doc[k] = "198.51.100.1"
				changed++
			}
		case strings.Contains(lk, "realname") || strings.Contains(lk, "real_name") || strings.Contains(lk, "idcard") || strings.Contains(lk, "id_card"):
			if s, ok := val.(string); ok && s != "" {
				doc[k] = "SANDBOX-" + strings.ToUpper(tag)
				changed++
			}
		case isSensitiveExplorerField(k):
			if s, ok := val.(string); ok && s != "" {
				doc[k] = ""
				changed++
			}
		default:
			if sub, ok := val.(map[string]any); ok {
				changed += anonymizeDocumentPII(sub, recordID+"."+k)
			}
		}
	}
	return changed
}

// ListExplorerCollections enumerates all active collections with live document counts and declared index summaries.
func (c *Coordinator) ListExplorerCollections(ctx context.Context) ([]storageport.ExplorerCollectionSummary, error) {
	c.mu.RLock()
	slotByOwner := maps.Clone(c.slots)
	c.mu.RUnlock()

	seen := map[string]bool{}
	var out []storageport.ExplorerCollectionSummary
	for _, sc := range c.schemaList() {
		owner := scopeOwner(sc.Scope)
		slot := slotByOwner[owner]
		if slot == nil {
			continue
		}
		gen, err := slot.acquire()
		if err != nil {
			continue
		}
		for _, colSpec := range sc.Spec.Collections {
			if seen[colSpec.Name] {
				continue
			}
			seen[colSpec.Name] = true
			count, _ := gen.backend.Collection(owner, colSpec.Name).Count(ctx, datastoreport.All())
			idxLabels := make([]string, 0, len(colSpec.Indexes))
			for _, idx := range colSpec.Indexes {
				parts := make([]string, 0, len(idx.Keys))
				for _, k := range idx.Keys {
					dir := "asc"
					if k.Direction == datastoreport.KeyDesc {
						dir = "desc"
					} else if k.Direction == datastoreport.KeyMultikey {
						dir = "multikey"
					}
					parts = append(parts, k.Field+":"+dir)
				}
				label := strings.Join(parts, ", ")
				if idx.Unique {
					label += " (unique)"
				}
				idxLabels = append(idxLabels, label)
			}
			out = append(out, storageport.ExplorerCollectionSummary{
				Owner:      owner,
				StoreID:    gen.endpoint.ID,
				Driver:     gen.backend.DriverName(),
				Collection: colSpec.Name,
				Count:      count,
				Indexes:    idxLabels,
			})
		}
		gen.release()
	}
	slices.SortFunc(out, func(a, b storageport.ExplorerCollectionSummary) int {
		return cmp.Or(strings.Compare(a.Owner, b.Owner), strings.Compare(a.Collection, b.Collection))
	})
	return out, nil
}

// QueryExplorerRecords executes a strictly read-only, bounded inspection query with mandatory recursive sensitive-field redaction.
func (c *Coordinator) QueryExplorerRecords(ctx context.Context, req storageport.ExplorerQueryRequest) (storageport.ExplorerQueryResult, error) {
	colName := strings.TrimSpace(req.Collection)
	if colName == "" {
		return storageport.ExplorerQueryResult{}, fmt.Errorf("%w: collection is required", storageport.ErrInvalidStorageState)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 25
	} else if limit > 100 {
		limit = 100
	}
	offset := max(req.Offset, 0)

	c.mu.RLock()
	slotByOwner := maps.Clone(c.slots)
	c.mu.RUnlock()

	var owner string
	for _, sc := range c.schemaList() {
		scOwner := scopeOwner(sc.Scope)
		if req.Owner != "" && scOwner != strings.TrimSpace(req.Owner) {
			continue
		}
		for _, colSpec := range sc.Spec.Collections {
			if colSpec.Name == colName {
				owner = scOwner
				break
			}
		}
		if owner != "" {
			break
		}
	}
	if owner == "" {
		return storageport.ExplorerQueryResult{}, fmt.Errorf("%w: collection %q not found", storageport.ErrStoreNotFound, colName)
	}
	slot := slotByOwner[owner]
	if slot == nil {
		return storageport.ExplorerQueryResult{}, datastoreport.ErrUnavailable
	}
	gen, err := slot.acquire()
	if err != nil {
		return storageport.ExplorerQueryResult{}, err
	}
	defer gen.release()

	filter := datastoreport.All()
	if id := strings.TrimSpace(req.RecordID); id != "" {
		filter = datastoreport.Eq("_id", id)
	} else if fk := strings.TrimSpace(req.FilterKey); fk != "" {
		if isSensitiveExplorerField(fk) {
			return storageport.ExplorerQueryResult{}, fmt.Errorf("%w: filtering on sensitive field %q is forbidden", storageport.ErrInvalidStorageState, fk)
		}
		filter = datastoreport.Eq(fk, strings.TrimSpace(req.FilterVal))
	}

	col := gen.backend.Collection(owner, colName)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return storageport.ExplorerQueryResult{}, err
	}
	var docs []datastoreport.Document
	if err := col.Find(ctx, filter, datastoreport.FindOptions{
		Limit: int64(limit),
		Skip:  int64(offset),
	}, &docs); err != nil {
		return storageport.ExplorerQueryResult{}, err
	}

	redactedTotal := 0
	records := make([]map[string]any, 0, len(docs))
	for _, d := range docs {
		cp := map[string]any(datastoreport.CloneDoc(d))
		redactedTotal += redactSensitiveMap(cp)
		records = append(records, cp)
	}
	return storageport.ExplorerQueryResult{
		Owner:          owner,
		StoreID:        gen.endpoint.ID,
		Driver:         gen.backend.DriverName(),
		Collection:     colName,
		Total:          total,
		RedactedFields: redactedTotal,
		Records:        records,
	}, nil
}

func isSensitiveExplorerField(key string) bool {
	lk := strings.ToLower(strings.TrimSpace(key))
	if lk == "_id" || lk == "id" || strings.HasSuffix(lk, "id") || strings.HasSuffix(lk, "_id") || strings.HasSuffix(lk, "key") && (lk == "assetkey" || lk == "objectkey" || lk == "dedupekey") {
		return false
	}
	for _, marker := range []string{
		"password", "passwd", "hash", "secret", "token", "totp",
		"privatekey", "private_key", "signingkey", "masterkey",
		"cookie", "credential", "cipher", "recoverycode", "idcard", "id_card",
	} {
		if strings.Contains(lk, marker) {
			return true
		}
	}
	return false
}

func redactSensitiveMap(m map[string]any) int {
	count := 0
	for k, v := range m {
		if isSensitiveExplorerField(k) {
			m[k] = "[REDACTED]"
			count++
			continue
		}
		switch sub := v.(type) {
		case map[string]any:
			count += redactSensitiveMap(sub)
		case datastoreport.Document:
			count += redactSensitiveMap(map[string]any(sub))
		case []any:
			for _, item := range sub {
				if itemMap, ok := item.(map[string]any); ok {
					count += redactSensitiveMap(itemMap)
				}
			}
		}
	}
	return count
}

func sanitizeArchiveName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}
