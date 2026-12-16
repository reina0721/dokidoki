package topology

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	clusterMigrationFenceTTL    = 30 * time.Minute
	clusterWriteFreezeTTL       = 2 * time.Minute
	defaultFreezePropagationGap = 80 * time.Millisecond
)

func newGovernanceID(prefix string) string {
	var b [8]byte
	// crypto/rand.Read on 8 bytes always succeeds on Linux; timestamp prefix guarantees uniqueness.
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%d-%s", prefix, time.Now().UTC().UnixMilli(), hex.EncodeToString(b[:]))
}

func (m *Manager) nextGovernanceID(prefix string) string {
	var b [8]byte
	// crypto/rand.Read on 8 bytes always succeeds on Linux; clock-sourced prefix preserves test ordering.
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%d-%s", prefix, clock.Now(m.clock).UTC().UnixMilli(), hex.EncodeToString(b[:]))
}

func (m *Manager) acquireClusterMigrationFence(ctx context.Context, scope, actor string) (string, func(), error) {
	nowMs := clock.Now(m.clock).UTC().UnixMilli()
	fenceID := m.nextGovernanceID("fence")
	expMs := nowMs + clusterMigrationFenceTTL.Milliseconds()
	err := m.updateMigrationsNamespaceCAS(ctx, actor, "acquire stateless_ha migration fence for "+scope, func(vals map[string]any) error {
		activeFence, _ := vals["activeFenceId"].(string)
		expiresAt := asInt64(vals["fenceExpiresAt"])
		if strings.TrimSpace(activeFence) != "" && expiresAt > nowMs {
			return fmt.Errorf("%w: cluster migration fence %q already held", storageport.ErrMigrationConflict, activeFence)
		}
		vals["activeFenceId"] = fenceID
		vals["fenceScope"] = scope
		vals["fenceExpiresAt"] = expMs
		return nil
	})
	if err != nil {
		if errors.Is(err, runtimecfg.ErrVersionConflict) {
			return "", nil, fmt.Errorf("%w: concurrent cluster migration fence contention", storageport.ErrMigrationConflict)
		}
		return "", nil, err
	}
	release := func() {
		relCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// Best-effort fence release; TTL expiry auto-reclaims the fence if control store is unreachable.
		_ = m.updateMigrationsNamespaceCAS(relCtx, actor, "release stateless_ha migration fence "+fenceID, func(vals map[string]any) error {
			curFence, _ := vals["activeFenceId"].(string)
			if curFence != fenceID {
				return errSkipCASMutation
			}
			vals["activeFenceId"] = ""
			vals["fenceScope"] = ""
			vals["fenceExpiresAt"] = int64(0)
			return nil
		})
	}
	return fenceID, release, nil
}

type fencedRollbackController interface {
	RollbackMigrationFenced(
		ctx context.Context,
		id, actor, clusterFenceID string,
		onFreeze func(ctx context.Context, freeze storageport.WriteFreeze) (func(context.Context), error),
		onRollback func(ctx context.Context, mig storageport.MigrationStatus) error,
	) (storageport.MigrationStatus, error)
}

type localWriteDrainBarrier interface {
	AwaitWriteDrain(ctx context.Context, freeze storageport.WriteFreeze) error
}

func (m *Manager) makeClusterWriteFreezeHook(actor string) func(ctx context.Context, freeze storageport.WriteFreeze) (func(context.Context), error) {
	return func(ctx context.Context, freeze storageport.WriteFreeze) (func(context.Context), error) {
		nowMs := clock.Now(m.clock).UTC().UnixMilli()
		token := strings.TrimSpace(freeze.Token)
		if token == "" {
			token = m.nextGovernanceID("wfreeze")
		}
		expMs := freeze.ExpiresAt
		if expMs <= nowMs {
			expMs = nowMs + clusterWriteFreezeTTL.Milliseconds()
		}
		owners := slices.Clone(freeze.SharedOwners)
		if owners == nil {
			owners = []string{}
		}
		publishedFreeze := storageport.WriteFreeze{
			Token:         token,
			ScopeKind:     freeze.ScopeKind,
			Target:        freeze.Target,
			SourceStoreID: freeze.SourceStoreID,
			SharedOwners:  owners,
			ExpiresAt:     expMs,
		}

		hasMigrationsNS := true
		err := m.updateMigrationsNamespaceCAS(ctx, actor, fmt.Sprintf("publish write freeze %s for %s:%s", token, freeze.ScopeKind, freeze.Target), func(vals map[string]any) error {
			vals["freezeToken"] = token
			vals["freezeScopeKind"] = freeze.ScopeKind
			vals["freezeTarget"] = freeze.Target
			vals["freezeSourceStoreId"] = freeze.SourceStoreID
			vals["freezeSharedOwners"] = owners
			vals["freezeExpiresAt"] = expMs
			return nil
		})
		if err != nil {
			if errors.Is(err, runtimecfg.ErrNotFound) && m.router.ClusterMode() != storageport.ClusterStatelessHA {
				hasMigrationsNS = false
			} else {
				return nil, err
			}
		}

		abortFreeze := func(cause error) (func(context.Context), error) {
			if hasMigrationsNS {
				// Clear published cluster write freeze before aborting migration freeze hook.
				_ = m.clearClusterWriteFreeze(context.Background(), token, actor)
				_, _ = m.admin.Reload(context.Background())
			}
			// Release local router write-freeze subscribers on aborted freeze barrier.
			_ = m.mutator.ApplyWriteFreeze(context.Background(), storageport.WriteFreeze{})
			return nil, cause
		}

		// 1. Active local pool write-drain barrier: fence local router subscribers and wait for in-flight local writers/transactions to drain.
		if err := m.mutator.ApplyWriteFreeze(ctx, publishedFreeze); err != nil {
			return abortFreeze(err)
		}
		if drainer, ok := m.dsGov.(localWriteDrainBarrier); ok && drainer != nil {
			if err := drainer.AwaitWriteDrain(ctx, publishedFreeze); err != nil {
				return abortFreeze(err)
			}
		}

		// 2. Broadcast immediate control-plane reload wakeup and confirm change_seq / freeze token / beacon stability across bounded polls.
		var targetSeq int64
		if hasMigrationsNS {
			if st, reloadErr := m.admin.Reload(ctx); reloadErr == nil {
				targetSeq = st.AppliedSeq
			} else {
				targetSeq = m.admin.ClusterStatus().AppliedSeq
			}
		}
		expectedBootID := m.bootstrapConfigID(m.router.Snapshot())

		verifyPropagationPass := func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if drainer, ok := m.dsGov.(localWriteDrainBarrier); ok && drainer != nil {
				if err := drainer.AwaitWriteDrain(ctx, publishedFreeze); err != nil {
					return err
				}
			}
			if hasMigrationsNS {
				st := m.admin.ClusterStatus()
				if st.AppliedSeq < targetSeq {
					if reloaded, rErr := m.admin.Reload(ctx); rErr == nil {
						st = reloaded
					}
					if st.AppliedSeq < targetSeq {
						return fmt.Errorf("%w: control-plane change_seq %d behind freeze watermark %d", runtimecfg.ErrUnavailable, st.AppliedSeq, targetSeq)
					}
				}
				rec, found, gErr := m.admin.GetNamespace(ctx, NamespaceMigrations)
				if gErr != nil {
					return gErr
				}
				if !found {
					return fmt.Errorf("%w: cluster write freeze %q disappeared during propagation confirmation", storageport.ErrMigrationConflict, token)
				}
				if curTok, _ := rec.Values["freezeToken"].(string); curTok != token {
					return fmt.Errorf("%w: cluster write freeze %q displaced by %q", storageport.ErrMigrationConflict, token, curTok)
				}
			}
			if dataDir := strings.TrimSpace(m.mutator.DataDir()); dataDir != "" && expectedBootID != "" {
				if beacon, exists, bErr := ReadBeacon(dataDir); bErr == nil && exists {
					if beaconID := strings.TrimSpace(beacon.ControlEndpoint.ID); beaconID != "" && beaconID != expectedBootID {
						return fmt.Errorf("%w: bootstrap beacon control endpoint switched from %q to %q during write freeze", storageport.ErrMigrationConflict, expectedBootID, beaconID)
					}
				}
			}
			return nil
		}

		if err := verifyPropagationPass(); err != nil {
			return abortFreeze(err)
		}

		waitDur := defaultFreezePropagationGap
		if m.freezePropagationWait != nil {
			waitDur = *m.freezePropagationWait
		}
		if waitDur > 0 {
			const minPolls = 3
			step := max(waitDur/minPolls, 5*time.Millisecond)
			if step > waitDur {
				step = waitDur
			}
			deadline := time.Now().Add(waitDur)
			for {
				remaining := time.Until(deadline)
				if remaining <= 0 {
					break
				}
				sleepDur := min(step, remaining)
				timer := time.NewTimer(sleepDur)
				select {
				case <-timer.C:
				case <-ctx.Done():
					timer.Stop()
					return abortFreeze(ctx.Err())
				}
				if err := verifyPropagationPass(); err != nil {
					return abortFreeze(err)
				}
			}
		}

		return func(unfreezeCtx context.Context) {
			if unfreezeCtx == nil || unfreezeCtx.Err() != nil {
				var cancel context.CancelFunc
				unfreezeCtx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
			}
			if hasMigrationsNS {
				// Best-effort unfreeze; topology swap and TTL expiry also release sibling writers.
				_ = m.clearClusterWriteFreeze(unfreezeCtx, token, actor)
				_, _ = m.admin.Reload(unfreezeCtx)
			}
			// Synchronously release local write-freeze barrier immediately upon cutover completion.
			_ = m.mutator.ApplyWriteFreeze(unfreezeCtx, storageport.WriteFreeze{})
		}, nil
	}
}

func (m *Manager) clearClusterWriteFreeze(ctx context.Context, token, actor string) error {
	return m.updateMigrationsNamespaceCAS(ctx, actor, "clear write freeze "+token, func(vals map[string]any) error {
		curToken, _ := vals["freezeToken"].(string)
		if curToken != token {
			return errSkipCASMutation
		}
		vals["freezeToken"] = ""
		vals["freezeScopeKind"] = ""
		vals["freezeTarget"] = ""
		vals["freezeSourceStoreId"] = ""
		vals["freezeSharedOwners"] = []string{}
		vals["freezeExpiresAt"] = int64(0)
		return nil
	})
}

// NodeHealthStatuses aggregates live EWMA telemetry, manual/auto cordon states, and local disk watermarks.
func (m *Manager) NodeHealthStatuses() []storageport.NodeHealthView {
	cur := m.router.Snapshot()
	byStore := map[string]storageport.NodeHealthView{}
	if m.dsGov != nil {
		for _, v := range m.dsGov.NodeHealthStatuses() {
			byStore[v.StoreID] = v
		}
	}
	blobQuotas := map[string]storageport.BlobQuotaStatus{}
	if qr, ok := m.objects.(storageport.BlobQuotaReporter); ok {
		for _, qs := range qr.BlobQuotaStatuses() {
			if qs.StoreID != "" {
				blobQuotas[qs.StoreID] = qs
			}
		}
	}
	usedPct, freeBytes := diskUsageStats(m.mutator.DataDir())
	m.govMu.RLock()
	manual := maps.Clone(m.manualCordons)
	m.govMu.RUnlock()

	nowMs := clock.Now(m.clock).UTC().UnixMilli()
	out := make([]storageport.NodeHealthView, 0, len(cur.Stores))
	for _, id := range slices.Sorted(maps.Keys(cur.Stores)) {
		ep := cur.Stores[id]
		view, ok := byStore[id]
		if !ok {
			view = storageport.NodeHealthView{
				StoreID:       id,
				Driver:        ep.Driver,
				Kind:          ep.Kind,
				State:         storageport.NodeHealthy,
				LastCheckedAt: nowMs,
			}
		}
		if manual[id] || cur.IsCordoned(id) {
			view.ManualCordon = true
			view.State = storageport.NodeCordoned
		}
		if ep.Locality == storageport.LocalityEmbeddedLocal && (usedPct > 0 || freeBytes > 0) {
			view.DiskUsedPct = usedPct
			view.DiskFreeBytes = freeBytes
			if usedPct >= 95.0 && view.State == storageport.NodeHealthy {
				view.State = storageport.NodeDegraded
			}
		}
		if bq, hasQuota := blobQuotas[id]; hasQuota && bq.SoftQuotaBytes > 0 {
			view.DiskUsedPct = bq.UsedPct
			view.DiskFreeBytes = bq.FreeBytes
			if (bq.Exceeded || bq.UsedPct >= 95.0) && view.State == storageport.NodeHealthy {
				view.State = storageport.NodeDegraded
			}
			if bq.Exceeded && view.LastError == "" {
				view.LastError = "soft quota exceeded"
			}
		}
		out = append(out, view)
	}
	return out
}

// SetNodeCordon isolates or restores traffic on a physical store node, persists the cordon state into
// system.topology in controlconfig so it survives restarts and syncs across all workers, and triggers
// live StoragePool standby promotion or read-replica isolation.
func (m *Manager) SetNodeCordon(ctx context.Context, storeID string, cordoned bool, actor string, note string) (storageport.NodeHealthView, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.NodeHealthView{}, err
	}
	id := strings.TrimSpace(storeID)
	if id == "" {
		return storageport.NodeHealthView{}, fmt.Errorf("%w: store ID is required", storageport.ErrInvalidStorageState)
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()

	cur := m.router.Snapshot()
	ep, exists := cur.Stores[id]
	if !exists {
		return storageport.NodeHealthView{}, fmt.Errorf("%w: store %q", storageport.ErrStoreNotFound, id)
	}

	curCordons := normalizeCordonedStores(cur.CordonedStores, cur.Stores)
	var candidateCordons []string
	for _, existingID := range curCordons {
		if existingID != id {
			candidateCordons = append(candidateCordons, existingID)
		}
	}
	if cordoned {
		candidateCordons = append(candidateCordons, id)
	}
	nextCordons := normalizeCordonedStores(candidateCordons, cur.Stores)

	if !slices.Equal(curCordons, nextCordons) {
		next := cur.Clone()
		next.CordonedStores = nextCordons
		if err := next.Validate(); err != nil {
			return storageport.NodeHealthView{}, err
		}
		if err := validateBindingKinds(next); err != nil {
			return storageport.NodeHealthView{}, err
		}
		changeNote := strings.TrimSpace(note)
		if changeNote == "" {
			if cordoned {
				changeNote = "cordon storage node " + id
			} else {
				changeNote = "uncordon storage node " + id
			}
		}
		if err := m.persistAndApplyLocked(ctx, next, &cur.Version, actor, changeNote); err != nil {
			return storageport.NodeHealthView{}, err
		}
	}

	m.govMu.Lock()
	if cordoned {
		m.manualCordons[id] = true
	} else {
		delete(m.manualCordons, id)
	}
	m.govMu.Unlock()

	if m.dsGov != nil {
		if view, ok := m.dsGov.SetNodeCordon(id, cordoned); ok {
			return view, nil
		}
	}
	state := storageport.NodeHealthy
	if cordoned {
		state = storageport.NodeCordoned
	}
	return storageport.NodeHealthView{
		StoreID:       id,
		Driver:        ep.Driver,
		Kind:          ep.Kind,
		State:         state,
		ManualCordon:  cordoned,
		LastCheckedAt: clock.Now(m.clock).UTC().UnixMilli(),
	}, nil
}

// ControlMigration pauses, resumes, throttles, cancels, or rolls back a live migration.
func (m *Manager) ControlMigration(ctx context.Context, id string, action storageport.MigrationAction, throttleBps int64, actor string) (storageport.MigrationStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.MigrationStatus{}, err
	}
	if status, handled, err := m.controlBlobMigration(ctx, id, action, actor); handled {
		return status, err
	}
	if m.dsGov == nil {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: datastore migration governance unavailable", storageport.ErrInvalidStorageState)
	}

	applyRollbackTopology := func(rbCtx context.Context, mig storageport.MigrationStatus) error {
		latest := m.router.Snapshot()
		next := latest.Clone()
		switch mig.ScopeKind {
		case "role":
			switch mig.Target {
			case storageport.RoleDefault:
				next.Bindings.Default = mig.SourceStoreID
			case storageport.RoleJobs:
				next.Bindings.Jobs = mig.SourceStoreID
			case storageport.RoleAudit:
				next.Bindings.Audit = mig.SourceStoreID
			}
		case "group":
			if next.Bindings.Groups == nil {
				next.Bindings.Groups = map[string]string{}
			}
			next.Bindings.Groups[mig.Target] = mig.SourceStoreID
		case "extension":
			if next.Bindings.Extensions == nil {
				next.Bindings.Extensions = map[string]string{}
			}
			next.Bindings.Extensions[mig.Target] = mig.SourceStoreID
		}
		if err := next.Validate(); err != nil {
			return err
		}
		if err := validateBindingKinds(next); err != nil {
			return err
		}
		note := fmt.Sprintf("rollback migration %s (%s:%s -> %s)", mig.ID, mig.ScopeKind, mig.Target, mig.SourceStoreID)
		return m.persistAndApplyLocked(rbCtx, next, &latest.Version, actor, note)
	}

	if action == storageport.MigrationRollback {
		if m.router.ClusterMode() == storageport.ClusterStatelessHA {
			snap := m.router.Snapshot()
			cfgEP, ok := snap.Stores[m.bootstrapConfigID(snap)]
			if !ok || cfgEP.Locality != storageport.LocalityNetworkShared {
				return storageport.MigrationStatus{}, storageport.ErrMigrationClusterUnsafe
			}
		}
		if !m.opMu.TryLock() {
			return storageport.MigrationStatus{}, storageport.ErrMigrationConflict
		}
		defer m.opMu.Unlock()

		fenceScope := "rollback:" + strings.TrimSpace(id)
		if m.migrator != nil {
			if migSt, found, gErr := m.migrator.GetMigration(ctx, id); gErr == nil && found && migSt.ScopeKind != "" && migSt.Target != "" {
				fenceScope = "rollback:" + migSt.ScopeKind + ":" + migSt.Target
			}
		}
		fenceID, releaseFence, fenceErr := m.acquireClusterMigrationFence(ctx, fenceScope, actor)
		if fenceErr != nil {
			if errors.Is(fenceErr, runtimecfg.ErrNotFound) && m.router.ClusterMode() != storageport.ClusterStatelessHA {
				fenceID = m.nextGovernanceID("fence")
				releaseFence = func() {}
			} else {
				return storageport.MigrationStatus{}, fenceErr
			}
		}
		defer releaseFence()

		freezeHook := m.makeClusterWriteFreezeHook(actor)
		if fc, ok := m.dsGov.(fencedRollbackController); ok && fc != nil {
			return fc.RollbackMigrationFenced(ctx, id, actor, fenceID, freezeHook, applyRollbackTopology)
		}
		return m.dsGov.ControlMigration(ctx, id, action, throttleBps, actor, applyRollbackTopology)
	}

	return m.dsGov.ControlMigration(ctx, id, action, throttleBps, actor, func(rbCtx context.Context, mig storageport.MigrationStatus) error {
		m.opMu.Lock()
		defer m.opMu.Unlock()
		return applyRollbackTopology(rbCtx, mig)
	})
}

func defaultBackupPolicy() storageport.BackupPolicy {
	return storageport.BackupPolicy{
		Enabled:           false,
		CronSchedule:      "0 3 * * *",
		IncludeBlobs:      false,
		VerifyAfterBackup: true,
		RetainCount:       14,
		PreUpdateHook:     true,
	}
}

// GetBackupPolicy returns the live panoramic scheduled backup policy.
func (m *Manager) GetBackupPolicy(ctx context.Context) (storageport.BackupPolicy, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	def := defaultBackupPolicy()
	rec, found, err := m.admin.GetNamespace(ctx, NamespaceBackupPolicy)
	if err != nil || !found || len(rec.RawJSON) == 0 {
		return def, err
	}
	out := def
	// Fallback to schema defaults if stored JSON contains partial or legacy fields.
	_ = json.Unmarshal(rec.RawJSON, &out)
	if out.RetainCount <= 0 {
		out.RetainCount = 14
	}
	if out.CronSchedule == "" {
		out.CronSchedule = "0 3 * * *"
	}
	return out, nil
}

// UpdateBackupPolicy persists updated automated backup, retention, and pre-update safety hook settings.
func (m *Manager) UpdateBackupPolicy(ctx context.Context, policy storageport.BackupPolicy, actor, note string) (storageport.BackupPolicy, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	policy.CronSchedule = strings.TrimSpace(policy.CronSchedule)
	if policy.CronSchedule == "" {
		policy.CronSchedule = "0 3 * * *"
	}
	if _, err := ParseCronSchedule(policy.CronSchedule); err != nil {
		return storageport.BackupPolicy{}, fmt.Errorf("%w: invalid cronSchedule %q: %v", storageport.ErrInvalidStorageState, policy.CronSchedule, err)
	}
	if policy.RetainCount <= 0 {
		policy.RetainCount = 14
	}
	values := map[string]any{
		"enabled":           policy.Enabled,
		"cronSchedule":      policy.CronSchedule,
		"includeBlobs":      policy.IncludeBlobs,
		"verifyAfterBackup": policy.VerifyAfterBackup,
		"targetBlobStoreId": strings.TrimSpace(policy.TargetBlobStoreID),
		"retainCount":       int64(policy.RetainCount),
		"preUpdateHook":     policy.PreUpdateHook,
	}
	if strings.TrimSpace(note) == "" {
		note = "update panoramic backup policy"
	}
	if _, err := m.admin.PutNamespace(ctx, NamespaceBackupPolicy, values, runtimecfg.PutNamespaceOptions{
		ActorAccountID: strings.TrimSpace(actor),
		ChangeNote:     note,
	}); err != nil {
		return storageport.BackupPolicy{}, err
	}
	return policy, nil
}

type controlPlaneArchive struct {
	ActiveKeyID      string                               `json:"activeKeyId,omitempty"`
	SealedNamespaces []runtimecfg.SealedNamespaceSnapshot `json:"sealedNamespaces,omitempty"`
	Namespaces       map[string]map[string]any            `json:"namespaces,omitempty"`
	Flags            []runtimecfg.FeatureFlag             `json:"flags,omitempty"`
}

type blobEntryManifest struct {
	Key         string `json:"key"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
}

func (m *Manager) backupsRootDir() string {
	base := strings.TrimSpace(m.mutator.DataDir())
	if base == "" {
		base = filepath.Join(os.TempDir(), "dokidoki-data")
	}
	return filepath.Join(base, "backups")
}

// CreateBackup captures a panoramic consistency snapshot across control-plane config, active datastores,
// and content-addressed incremental object blobs, with SHA-256 verification and retention pruning.
func (m *Manager) CreateBackup(ctx context.Context, req storageport.BackupRequest, actor string) (storageport.BackupRecord, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	nowMs := clock.Now(m.clock).UTC().UnixMilli()
	trigger := strings.TrimSpace(req.Trigger)
	if trigger == "" {
		trigger = "manual"
	}
	backupID := m.nextGovernanceID("bkp")
	rootDir := m.backupsRootDir()
	bkpDir := filepath.Join(rootDir, backupID)
	casBlobDir := filepath.Join(rootDir, "_cas_blobs")
	if err := os.MkdirAll(bkpDir, 0o700); err != nil {
		return storageport.BackupRecord{}, err
	}

	m.backupGCMu.RLock()
	gcUnlocked := false
	unlockGC := func() {
		if !gcUnlocked {
			gcUnlocked = true
			m.backupGCMu.RUnlock()
		}
	}
	defer unlockGC()

	var keyFP string
	if ks, err := m.KeyringStatus(ctx); err == nil {
		keyFP = ks.ActiveKeyID
	}

	rec := storageport.BackupRecord{
		ID:              backupID,
		Label:           strings.TrimSpace(req.Label),
		Trigger:         trigger,
		State:           "running",
		KeyFingerprint:  keyFP,
		ArchiveLocation: bkpDir,
		ActorAccountID:  strings.TrimSpace(actor),
		CreatedAt:       nowMs,
	}

	// 1. Export control-plane namespaces (preserving raw sealed secret envelopes when supported) and all feature flags.
	var ctrlArchive controlPlaneArchive
	if sealedStore, ok := m.admin.(runtimecfg.SealedBackupStore); ok && sealedStore != nil {
		activeKeyID, snapshots, exportErr := sealedStore.ExportSealedNamespaces(ctx)
		if exportErr != nil {
			rec.State = "failed"
			rec.Error = "control-plane snapshot failed"
			// Persist failure manifest before returning primary control-plane export error.
			_ = writeBackupManifest(bkpDir, rec)
			return rec, exportErr
		}
		if activeKeyID != "" && rec.KeyFingerprint == "" {
			rec.KeyFingerprint = activeKeyID
		}
		ctrlArchive.ActiveKeyID = activeKeyID
		for _, snap := range snapshots {
			if snap.Namespace == NamespaceMigrations {
				continue
			}
			ctrlArchive.SealedNamespaces = append(ctrlArchive.SealedNamespaces, snap)
		}
	} else {
		ctrlArchive.Namespaces = map[string]map[string]any{}
		for _, spec := range m.admin.ListSchemas() {
			if spec.Namespace == NamespaceMigrations {
				continue
			}
			nsRec, found, getErr := m.admin.GetNamespace(ctx, spec.Namespace)
			if getErr != nil {
				rec.State = "failed"
				rec.Error = "control-plane snapshot failed"
				// Persist failure manifest before returning primary namespace export error.
				_ = writeBackupManifest(bkpDir, rec)
				return rec, getErr
			}
			if found && len(nsRec.Values) > 0 {
				ctrlArchive.Namespaces[spec.Namespace] = maps.Clone(nsRec.Values)
			}
		}
	}
	for page := 1; ; page++ {
		flags, total, fErr := m.admin.ListFlags(ctx, page, 100)
		if fErr != nil {
			rec.State = "failed"
			rec.Error = "feature-flag snapshot failed"
			// Persist failure manifest before returning primary flag export error.
			_ = writeBackupManifest(bkpDir, rec)
			return rec, fErr
		}
		ctrlArchive.Flags = append(ctrlArchive.Flags, flags...)
		if len(flags) < 100 || (total > 0 && int64(len(ctrlArchive.Flags)) >= total) {
			break
		}
	}
	ctrlBytes, err := json.MarshalIndent(ctrlArchive, "", "  ")
	if err != nil {
		return rec, err
	}
	if err := os.WriteFile(filepath.Join(bkpDir, "control-plane.json"), ctrlBytes, 0o600); err != nil {
		return rec, err
	}

	// 2. Export all active datastores (SQLite online snapshots + cross-engine .jsonl.zst archives).
	if m.dsGov != nil {
		dsDir := filepath.Join(bkpDir, "datastores")
		stores, cols, docs, dsErr := m.dsGov.ExportPanoramicDatastores(ctx, dsDir)
		if dsErr != nil {
			rec.State = "failed"
			rec.Error = "datastore snapshot failed"
			// Best-effort failure manifest write before returning primary datastore error.
			_ = writeBackupManifest(bkpDir, rec)
			return rec, dsErr
		}
		rec.IncludedStores = stores
		rec.TotalCollections = cols
		rec.TotalDocuments = docs
	}

	// 3. Content-addressed incremental blob backup (streaming SHA-256 deduplicated across snapshots without RAM buffering).
	if req.IncludeBlobs && m.objects != nil {
		if err := os.MkdirAll(casBlobDir, 0o700); err != nil {
			rec.State = "failed"
			rec.Error = "blob CAS directory initialization failed"
			// Persist failure manifest before returning primary CAS directory error.
			_ = writeBackupManifest(bkpDir, rec)
			return rec, err
		}
		var blobManifest []blobEntryManifest
		contToken := ""
		for {
			listOut, lErr := m.objects.ListPrefix(ctx, "", 250, contToken)
			if lErr != nil {
				rec.State = "failed"
				rec.Error = "object store enumeration failed"
				// Persist failure manifest before returning primary object listing error.
				_ = writeBackupManifest(bkpDir, rec)
				return rec, lErr
			}
			for _, obj := range listOut.Objects {
				if strings.HasPrefix(obj.Key, "backups/") {
					continue
				}
				got, gErr := m.objects.GetObject(ctx, objectstore.GetInput{Key: obj.Key})
				if gErr != nil {
					if errors.Is(gErr, objectstore.ErrNotFound) {
						continue
					}
					rec.State = "failed"
					rec.Error = "object stream open failed"
					// Persist failure manifest before returning primary object stream error.
					_ = writeBackupManifest(bkpDir, rec)
					return rec, gErr
				}
				if got.Body == nil {
					continue
				}
				sumHex, written, streamErr := streamBlobToCAS(casBlobDir, got.Body)
				// Close object read stream after streaming copy finishes or aborts.
				_ = got.Body.Close()
				if streamErr != nil {
					rec.State = "failed"
					rec.Error = "object CAS stream write failed"
					// Persist failure manifest before returning primary CAS write error.
					_ = writeBackupManifest(bkpDir, rec)
					return rec, streamErr
				}
				blobManifest = append(blobManifest, blobEntryManifest{
					Key:         obj.Key,
					ContentType: got.Info.ContentType,
					Size:        written,
					SHA256:      sumHex,
				})
				rec.BlobObjects++
				rec.BlobBytes += written
			}
			if !listOut.Truncated || listOut.NextContinuationToken == "" {
				break
			}
			contToken = listOut.NextContinuationToken
		}
		rawBlobs, mErr := json.MarshalIndent(blobManifest, "", "  ")
		if mErr != nil {
			return rec, mErr
		}
		if err := os.WriteFile(filepath.Join(bkpDir, "blobs-manifest.json"), rawBlobs, 0o600); err != nil {
			return rec, err
		}
	}

	// 4. Optional dry-run restore verification before sealing completed status.
	if req.VerifyRestore && m.dsGov != nil {
		rec.State = "verifying"
		if vErr := m.dsGov.VerifyPanoramicDatastores(ctx, filepath.Join(bkpDir, "datastores")); vErr != nil {
			rec.State = "failed"
			rec.Error = "backup restore verification failed"
			// Best-effort failure manifest write before surfacing verification failure.
			_ = writeBackupManifest(bkpDir, rec)
			return rec, vErr
		}
		rec.VerifiedRestore = true
	}

	// 5. Compute total archive size & manifest SHA-256 digest.
	archiveSize, sumHex := computeDirectoryDigest(bkpDir)
	rec.ArchiveSizeBytes = archiveSize
	rec.ChecksumSHA256 = sumHex
	rec.State = "completed"
	rec.CompletedAt = clock.Now(m.clock).UTC().UnixMilli()
	if err := writeBackupManifest(bkpDir, rec); err != nil {
		return rec, err
	}

	// Release active backup GC read-lock once blobs-manifest.json and backup-manifest.json are durable on disk.
	unlockGC()

	// Mirror manifest into object storage when available for remote disaster-recovery visibility.
	if m.objects != nil {
		if manifestRaw, rErr := os.ReadFile(filepath.Join(bkpDir, "backup-manifest.json")); rErr == nil {
			// Best-effort remote manifest mirror; local snapshot is already sealed and verified.
			_, _ = m.objects.PutObject(ctx, objectstore.PutInput{
				Key:         "backups/" + backupID + "/backup-manifest.json",
				Body:        bytes.NewReader(manifestRaw),
				Size:        int64(len(manifestRaw)),
				ContentType: "application/json",
			})
		}
	}

	// Enforce retention pruning and unreferenced CAS blob GC on local snapshots.
	if pol, err := m.GetBackupPolicy(ctx); err == nil && pol.RetainCount > 0 {
		if trigger == "auto_scheduled" || trigger == "scheduled" {
			m.pruneScheduledBackups(ctx, pol.RetainCount)
		} else {
			m.pruneExcessBackups(pol.RetainCount)
		}
	}
	return rec, nil
}

func streamBlobToCAS(casBlobDir string, body io.Reader) (string, int64, error) {
	tmpFile, err := os.CreateTemp(casBlobDir, "cas-*.tmp")
	if err != nil {
		return "", 0, err
	}
	tmpPath := tmpFile.Name()
	if chmodErr := tmpFile.Chmod(0o600); chmodErr != nil {
		// Close temporary CAS file handle before removing it on Chmod failure.
		_ = tmpFile.Close()
		// Remove uncommitted temporary CAS file after Chmod failure.
		_ = os.Remove(tmpPath)
		return "", 0, chmodErr
	}

	hasher := sha256.New()
	written, copyErr := io.Copy(tmpFile, io.TeeReader(body, hasher))
	closeErr := tmpFile.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		// Remove incomplete temporary CAS blob file after streaming write failure.
		_ = os.Remove(tmpPath)
		return "", 0, err
	}

	sumHex := hex.EncodeToString(hasher.Sum(nil))
	casPath := filepath.Join(casBlobDir, sumHex+".blob")
	if _, statErr := os.Stat(casPath); statErr == nil {
		// Identical content-addressed blob already exists on disk; discard duplicate temporary file.
		_ = os.Remove(tmpPath)
		return sumHex, written, nil
	}
	if renErr := os.Rename(tmpPath, casPath); renErr != nil {
		if _, stat2Err := os.Stat(casPath); stat2Err == nil {
			// Concurrent backup atomically committed the same content-addressed blob first.
			_ = os.Remove(tmpPath)
			return sumHex, written, nil
		}
		// Clean up uncommitted temporary CAS blob file when rename fails.
		_ = os.Remove(tmpPath)
		return "", 0, renErr
	}
	return sumHex, written, nil
}

func writeBackupManifest(bkpDir string, rec storageport.BackupRecord) error {
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(bkpDir, "backup-manifest.json"), raw, 0o600)
}

func computeDirectoryDigest(dir string) (int64, string) {
	var totalBytes int64
	h := sha256.New()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, ""
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	for _, name := range names {
		if name == "backup-manifest.json" {
			continue
		}
		p := filepath.Join(dir, name)
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if info.IsDir() {
			subBytes, subSum := computeDirectoryDigest(p)
			totalBytes += subBytes
			// hash.Hash.Write never returns an error.
			_, _ = h.Write([]byte(name + ":" + subSum + "\n"))
			continue
		}
		totalBytes += info.Size()
		f, oErr := os.Open(p)
		if oErr != nil {
			continue
		}
		fileHash := sha256.New()
		_, copyErr := io.Copy(fileHash, f)
		// Read-only digest pass completed; close error on read-only file handle is non-actionable.
		_ = f.Close()
		if copyErr == nil {
			// hash.Hash.Write never returns an error.
			_, _ = h.Write([]byte(name + ":" + hex.EncodeToString(fileHash.Sum(nil)) + "\n"))
		}
	}
	return totalBytes, hex.EncodeToString(h.Sum(nil))
}

func (m *Manager) pruneExcessBackups(retain int) {
	m.backupGCMu.Lock()
	defer m.backupGCMu.Unlock()

	items, err := m.ListBackups(context.Background(), 0)
	if err != nil {
		return
	}
	if len(items) > retain {
		for _, old := range items[retain:] {
			if old.ID != "" {
				// Best-effort retention cleanup of expired snapshot directory.
				_ = os.RemoveAll(filepath.Join(m.backupsRootDir(), filepath.Base(old.ID)))
			}
		}
	}
	m.gcUnreferencedCASBlobsLocked()
}

// gcUnreferencedCASBlobsLocked scans all surviving backup directories' blob manifests and deletes
// orphaned .blob files in backups/_cas_blobs/. Caller must hold m.backupGCMu.Lock().
func (m *Manager) gcUnreferencedCASBlobsLocked() {
	rootDir := m.backupsRootDir()
	casDir := filepath.Join(rootDir, "_cas_blobs")
	casEntries, err := os.ReadDir(casDir)
	if err != nil {
		return
	}
	dirEntries, err := os.ReadDir(rootDir)
	if err != nil {
		return
	}

	referenced := map[string]bool{}
	for _, e := range dirEntries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		subDir := filepath.Join(rootDir, e.Name())
		for _, manifestName := range []string{"blobs-manifest.json", "blobs.json"} {
			raw, rErr := os.ReadFile(filepath.Join(subDir, manifestName))
			if errors.Is(rErr, os.ErrNotExist) {
				continue
			}
			if rErr != nil {
				// Fail closed on I/O read errors so potentially referenced CAS blobs are never deleted prematurely.
				return
			}
			var entries []blobEntryManifest
			if err := json.Unmarshal(raw, &entries); err != nil {
				return
			}
			for _, item := range entries {
				cleanHash := strings.ToLower(strings.TrimSpace(filepath.Base(item.SHA256)))
				if cleanHash != "" && cleanHash != "." && cleanHash != ".." {
					referenced[cleanHash] = true
				}
			}
		}
	}

	for _, ce := range casEntries {
		if ce.IsDir() || !strings.HasSuffix(ce.Name(), ".blob") {
			continue
		}
		hashHex := strings.ToLower(strings.TrimSuffix(ce.Name(), ".blob"))
		if !referenced[hashHex] {
			// Delete orphaned CAS blob no longer referenced by any retained backup manifest.
			_ = os.Remove(filepath.Join(casDir, ce.Name()))
		}
	}
}

// ListBackups enumerates persisted panoramic snapshots newest-first.
func (m *Manager) ListBackups(_ context.Context, limit int) ([]storageport.BackupRecord, error) {
	rootDir := m.backupsRootDir()
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []storageport.BackupRecord{}, nil
		}
		return nil, err
	}
	var out []storageport.BackupRecord
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		raw, rErr := os.ReadFile(filepath.Join(rootDir, e.Name(), "backup-manifest.json"))
		if rErr != nil {
			continue
		}
		var rec storageport.BackupRecord
		if json.Unmarshal(raw, &rec) == nil && rec.ID != "" {
			out = append(out, rec)
		}
	}
	slices.SortFunc(out, func(a, b storageport.BackupRecord) int {
		return cmp.Or(cmp.Compare(b.CreatedAt, a.CreatedAt), strings.Compare(b.ID, a.ID))
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// RestoreBackup verifies archive integrity and restores control-plane settings, datastores, and CAS blobs.
func (m *Manager) RestoreBackup(ctx context.Context, backupID string, actor string) (storageport.BackupRecord, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cleanID := filepath.Base(strings.TrimSpace(backupID))
	if cleanID == "" || cleanID == "." || cleanID == ".." {
		return storageport.BackupRecord{}, fmt.Errorf("%w: invalid backupId", storageport.ErrInvalidStorageState)
	}

	m.backupGCMu.RLock()
	defer m.backupGCMu.RUnlock()

	bkpDir := filepath.Join(m.backupsRootDir(), cleanID)
	raw, err := os.ReadFile(filepath.Join(bkpDir, "backup-manifest.json"))
	if err != nil {
		return storageport.BackupRecord{}, fmt.Errorf("%w: backup %q not found", storageport.ErrStoreNotFound, cleanID)
	}
	var rec storageport.BackupRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return storageport.BackupRecord{}, err
	}
	if rec.ChecksumSHA256 != "" {
		if _, gotSum := computeDirectoryDigest(bkpDir); gotSum != rec.ChecksumSHA256 {
			return rec, fmt.Errorf("%w: backup %q checksum mismatch", storageport.ErrInvalidStorageState, cleanID)
		}
	}

	// 1. Restore datastores first (verifies per-collection zstd checksums and clears stale rows before writing).
	if m.dsGov != nil {
		dsDir := filepath.Join(bkpDir, "datastores")
		if _, statErr := os.Stat(filepath.Join(dsDir, "datastores-manifest.json")); statErr == nil {
			if err := m.dsGov.RestorePanoramicDatastores(ctx, dsDir); err != nil {
				return rec, err
			}
		}
	}

	// 2. Restore control-plane sealed namespaces (preserving current bootstrap topology) and all feature flags.
	ctrlRaw, rErr := os.ReadFile(filepath.Join(bkpDir, "control-plane.json"))
	if rErr != nil && !errors.Is(rErr, os.ErrNotExist) {
		return rec, rErr
	}
	if rErr == nil {
		var ctrl controlPlaneArchive
		if err := json.Unmarshal(ctrlRaw, &ctrl); err != nil {
			return rec, fmt.Errorf("decode control-plane.json: %w", err)
		}
		trimmedActor := strings.TrimSpace(actor)
		if len(ctrl.SealedNamespaces) > 0 {
			filtered := make([]runtimecfg.SealedNamespaceSnapshot, 0, len(ctrl.SealedNamespaces))
			for _, snap := range ctrl.SealedNamespaces {
				if snap.Namespace == Namespace || snap.Namespace == NamespaceMigrations {
					continue
				}
				filtered = append(filtered, snap)
			}
			if sealedStore, ok := m.admin.(runtimecfg.SealedBackupStore); ok && sealedStore != nil {
				if err := sealedStore.RestoreSealedNamespaces(ctx, filtered, trimmedActor); err != nil {
					return rec, fmt.Errorf("restore control-plane namespaces: %w", err)
				}
			} else {
				for _, snap := range filtered {
					var vals map[string]any
					if err := json.Unmarshal(snap.RawSealedJSON, &vals); err != nil {
						return rec, fmt.Errorf("decode namespace %q: %w", snap.Namespace, err)
					}
					if _, putErr := m.admin.PutNamespace(ctx, snap.Namespace, vals, runtimecfg.PutNamespaceOptions{
						ActorAccountID: trimmedActor,
						ChangeNote:     "restore from backup " + cleanID,
					}); putErr != nil && !errors.Is(putErr, runtimecfg.ErrNotFound) {
						return rec, fmt.Errorf("restore namespace %q: %w", snap.Namespace, putErr)
					}
				}
			}
		} else if len(ctrl.Namespaces) > 0 {
			for _, ns := range slices.Sorted(maps.Keys(ctrl.Namespaces)) {
				if ns == Namespace || ns == NamespaceMigrations {
					continue
				}
				vals := ctrl.Namespaces[ns]
				if _, putErr := m.admin.PutNamespace(ctx, ns, vals, runtimecfg.PutNamespaceOptions{
					ActorAccountID: trimmedActor,
					ChangeNote:     "restore from backup " + cleanID,
				}); putErr != nil && !errors.Is(putErr, runtimecfg.ErrNotFound) {
					return rec, fmt.Errorf("restore namespace %q: %w", ns, putErr)
				}
			}
		}

		for _, fl := range ctrl.Flags {
			_, cErr := m.admin.CreateFlag(ctx, runtimecfg.CreateFlagInput{
				Key:            fl.Key,
				Description:    fl.Description,
				Enabled:        fl.Enabled,
				KillSwitch:     fl.KillSwitch,
				RolloutPercent: fl.RolloutPercent,
				AllowRoles:     fl.AllowRoles,
				AllowUIDs:      fl.AllowUIDs,
				DenyUIDs:       fl.DenyUIDs,
				Variant:        fl.Variant,
				ActorAccountID: trimmedActor,
				Reason:         "restore from backup " + cleanID,
			})
			if errors.Is(cErr, runtimecfg.ErrAlreadyExists) {
				desc := fl.Description
				en := fl.Enabled
				ks := fl.KillSwitch
				rp := fl.RolloutPercent
				roles := fl.AllowRoles
				uids := fl.AllowUIDs
				deny := fl.DenyUIDs
				variant := fl.Variant
				if _, uErr := m.admin.UpdateFlag(ctx, fl.Key, runtimecfg.PatchFlagInput{
					Description:    &desc,
					Enabled:        &en,
					KillSwitch:     &ks,
					RolloutPercent: &rp,
					AllowRoles:     &roles,
					AllowUIDs:      &uids,
					DenyUIDs:       &deny,
					Variant:        &variant,
					ActorAccountID: trimmedActor,
					Reason:         "restore from backup " + cleanID,
				}); uErr != nil {
					return rec, fmt.Errorf("restore feature flag %q: %w", fl.Key, uErr)
				}
			} else if cErr != nil {
				return rec, fmt.Errorf("restore feature flag %q: %w", fl.Key, cErr)
			}
		}
	}

	// 3. Stream content-addressed blobs directly from disk into active object storage without RAM buffering.
	if m.objects != nil {
		blobRaw, bReadErr := os.ReadFile(filepath.Join(bkpDir, "blobs-manifest.json"))
		if bReadErr != nil && !errors.Is(bReadErr, os.ErrNotExist) {
			return rec, bReadErr
		}
		if bReadErr == nil {
			var entries []blobEntryManifest
			if err := json.Unmarshal(blobRaw, &entries); err != nil {
				return rec, fmt.Errorf("decode blobs-manifest.json: %w", err)
			}
			casDir := filepath.Join(m.backupsRootDir(), "_cas_blobs")
			for _, entry := range entries {
				casPath := filepath.Join(casDir, filepath.Base(entry.SHA256)+".blob")
				f, bErr := os.Open(casPath)
				if bErr != nil {
					return rec, fmt.Errorf("open CAS blob %s for %q: %w", entry.SHA256, entry.Key, bErr)
				}
				size := entry.Size
				if info, sErr := f.Stat(); sErr == nil && info.Size() >= 0 {
					size = info.Size()
				}
				_, putErr := m.objects.PutObject(ctx, objectstore.PutInput{
					Key:         entry.Key,
					Body:        f,
					Size:        size,
					ContentType: entry.ContentType,
				})
				// Close read-only CAS blob handle once object upload stream completes.
				_ = f.Close()
				if putErr != nil {
					return rec, fmt.Errorf("restore blob %q: %w", entry.Key, putErr)
				}
			}
		}
	}

	rec.VerifiedRestore = true
	return rec, nil
}

// StartClone executes a skeleton, sliced, or full sanitized clone into an isolated target database endpoint.
func (m *Manager) StartClone(ctx context.Context, req storageport.CloneRequest, actor string) (storageport.CloneStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if m.dsGov == nil {
		return storageport.CloneStatus{}, fmt.Errorf("%w: datastore clone governance unavailable", storageport.ErrInvalidStorageState)
	}
	candidate := req.TargetEndpoint.Clone()
	if strings.TrimSpace(candidate.ID) == "" {
		candidate.ID = "clone_target"
	}
	normalizedEP, err := normalizeEndpoint(candidate)
	if err != nil {
		return storageport.CloneStatus{}, err
	}
	if !storageport.IsDataStoreKind(normalizedEP.Kind) {
		return storageport.CloneStatus{}, fmt.Errorf("%w: clone target requires relational or document engine, got %s", storageport.ErrEngineIncompatible, normalizedEP.Kind)
	}

	// Safety guard: never allow a clone operation to overwrite an active live store path or URI.
	cur := m.router.Snapshot()
	for _, live := range cur.Stores {
		if (normalizedEP.Path != "" && normalizedEP.Path == live.Path) ||
			(normalizedEP.URI != "" && normalizedEP.URI == live.URI && normalizedEP.Database == live.Database) {
			return storageport.CloneStatus{}, fmt.Errorf("%w: clone target overlaps active store %q", storageport.ErrStoreInUse, live.ID)
		}
	}

	mode := req.Mode
	if mode == "" {
		mode = storageport.CloneSliced
	}
	nowMs := clock.Now(m.clock).UTC().UnixMilli()
	targetSummary := normalizedEP.Path
	if targetSummary == "" {
		targetSummary = normalizedEP.Database
	}
	st := storageport.CloneStatus{
		ID:             newGovernanceID("cln"),
		Mode:           mode,
		State:          "running",
		TargetDriver:   normalizedEP.Driver,
		TargetSummary:  targetSummary,
		ActorAccountID: strings.TrimSpace(actor),
		StartedAt:      nowMs,
	}
	if req.QuarantineSideEffects {
		st.QuarantinedIntegrations = []string{
			"integrations.maildelivery",
			"integrations.webpush",
			"integrations.realname",
		}
	}

	execReq := req
	execReq.Mode = mode
	execReq.TargetEndpoint = normalizedEP
	cols, docs, anon, cloneErr := m.dsGov.CloneToEndpoint(ctx, execReq)
	st.ClonedCollections = cols
	st.ClonedDocuments = docs
	st.AnonymizedRecords = anon
	st.CompletedAt = clock.Now(m.clock).UTC().UnixMilli()
	if cloneErr != nil {
		st.State = "failed"
		st.Error = "clone execution failed"
	} else {
		st.State = "completed"
	}

	m.govMu.Lock()
	m.cloneHistory = append([]storageport.CloneStatus{st}, m.cloneHistory...)
	if len(m.cloneHistory) > 100 {
		m.cloneHistory = m.cloneHistory[:100]
	}
	m.govMu.Unlock()

	return st, cloneErr
}

// ListClones returns recent sanitized clone executions newest-first.
func (m *Manager) ListClones(_ context.Context, limit int) ([]storageport.CloneStatus, error) {
	m.govMu.RLock()
	out := slices.Clone(m.cloneHistory)
	m.govMu.RUnlock()
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ListExplorerCollections delegates read-only collection & index enumeration to DataStoreGovernance.
func (m *Manager) ListExplorerCollections(ctx context.Context) ([]storageport.ExplorerCollectionSummary, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if m.dsGov == nil {
		return []storageport.ExplorerCollectionSummary{}, nil
	}
	return m.dsGov.ListExplorerCollections(ctx)
}

// QueryExplorerRecords delegates read-only redacted record inspection to DataStoreGovernance.
func (m *Manager) QueryExplorerRecords(ctx context.Context, req storageport.ExplorerQueryRequest) (storageport.ExplorerQueryResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if m.dsGov == nil {
		return storageport.ExplorerQueryResult{}, fmt.Errorf("%w: data explorer unavailable", storageport.ErrInvalidStorageState)
	}
	return m.dsGov.QueryExplorerRecords(ctx, req)
}

func (m *Manager) executeBlobMigrationLocked(ctx context.Context, req storageport.MigrationRequest, scopeKind, target, targetStoreID, actor string) (storageport.MigrationStatus, error) {
	bm, ok := m.blobMigrators.Primary()
	if !ok || bm.CopyAll == nil {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: blob migrator is unavailable", storageport.ErrInvalidStorageState)
	}
	cur := m.router.Snapshot()
	targetPool, ok := cur.ResolvePool(targetStoreID)
	if !ok {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: target store %q", storageport.ErrStoreNotFound, targetStoreID)
	}
	if targetPool.Primary.Kind != storageport.KindBlob {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: target store %q has non-blob kind %s", storageport.ErrEngineIncompatible, targetStoreID, targetPool.Primary.Kind)
	}

	var (
		sourcePool    storageport.ResolvedPool
		hasSource     bool
		canonicalKind = "role"
	)
	if scopeKind == "role" {
		sourcePool, hasSource = cur.ResolveRolePool(storageport.RoleBlob)
	} else {
		canonicalKind = "domain_blob"
		sourcePool, hasSource = cur.ResolveDomainBlobPool(target)
	}
	if !hasSource {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: %s %q", storageport.ErrSlotUnbound, canonicalKind, target)
	}
	if sourcePool.Primary.ID == targetPool.Primary.ID {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: source and target store %q must differ", storageport.ErrInvalidStorageState, sourcePool.Primary.ID)
	}

	if m.router.ClusterMode() == storageport.ClusterStatelessHA {
		_, releaseFence, fenceErr := m.acquireClusterMigrationFence(ctx, canonicalKind+":"+target, actor)
		if fenceErr != nil {
			return storageport.MigrationStatus{}, fenceErr
		}
		defer releaseFence()
	}

	nowMs := clock.Now(m.clock).UTC().UnixMilli()
	migID := newGovernanceID("mig-blob")
	st := storageport.MigrationStatus{
		ID:                  migID,
		ScopeKind:           canonicalKind,
		Target:              target,
		SourceStoreID:       sourcePool.Primary.ID,
		TargetStoreID:       targetStoreID,
		CopyOnly:            req.CopyOnly,
		ShadowVerify:        req.ShadowVerify,
		IncludeBlobs:        true,
		State:               "copying",
		TotalCollections:    1,
		ThrottleBytesPerSec: req.ThrottleBytesPerSec,
		ActorAccountID:      strings.TrimSpace(actor),
		StartedAt:           nowMs,
		UpdatedAt:           nowMs,
	}
	m.upsertBlobMigrationStatus(st)

	prog, copyErr := bm.CopyAll(ctx, sourcePool.Primary, targetPool.Primary, req.ThrottleBytesPerSec, func(p storageport.BlobMigrationProgress) error {
		st.BlobCopiedObjects = p.CopiedObjects
		st.BlobCopiedBytes = p.CopiedBytes
		st.CopiedDocuments = p.CopiedObjects
		st.UpdatedAt = clock.Now(m.clock).UTC().UnixMilli()
		m.upsertBlobMigrationStatus(st)
		return ctx.Err()
	})
	if copyErr != nil {
		st.State = "failed"
		st.Error = "blob migration failed"
		st.UpdatedAt = clock.Now(m.clock).UTC().UnixMilli()
		m.upsertBlobMigrationStatus(st)
		return st, copyErr
	}

	st.BlobCopiedObjects = prog.CopiedObjects
	st.BlobCopiedBytes = prog.CopiedBytes
	st.CopiedDocuments = prog.CopiedObjects
	st.CompletedCollections = 1

	if !req.CopyOnly {
		st.State = "cutting_over"
		m.upsertBlobMigrationStatus(st)

		latest := m.router.Snapshot()
		if !topologiesEqual(cur, latest) {
			st.State = "failed"
			st.Error = "topology version changed during blob migration"
			m.upsertBlobMigrationStatus(st)
			return st, runtimecfg.ErrVersionConflict
		}
		next := latest.Clone()
		// When migrating into a StoragePool whose FallbackReadStoreID is unset, automatically
		// wire FallbackReadStoreID to the previous source primary so concurrent uploads completing
		// during CopyAll never 404 after cutover.
		if pool, isPool := next.Pools[targetStoreID]; isPool && strings.TrimSpace(pool.FallbackReadStoreID) == "" &&
			sourcePool.Primary.ID != "" && sourcePool.Primary.ID != pool.Primary {
			if _, srcExists := next.Stores[sourcePool.Primary.ID]; srcExists {
				pool.FallbackReadStoreID = sourcePool.Primary.ID
				next.Pools[targetStoreID] = pool
			}
		}
		if canonicalKind == "role" {
			next.Bindings.Blob = targetStoreID
		} else {
			if next.Bindings.DomainBlobs == nil {
				next.Bindings.DomainBlobs = map[string]string{}
			}
			next.Bindings.DomainBlobs[target] = targetStoreID
		}
		if err := next.Validate(); err != nil {
			st.State = "failed"
			st.Error = "target topology validation failed"
			m.upsertBlobMigrationStatus(st)
			return st, err
		}
		if err := validateBindingKinds(next); err != nil {
			st.State = "failed"
			st.Error = "target binding kind validation failed"
			m.upsertBlobMigrationStatus(st)
			return st, err
		}
		note := fmt.Sprintf("blob migration cutover %s:%s -> %s", canonicalKind, target, targetStoreID)
		if err := m.persistAndApplyLocked(ctx, next, &latest.Version, actor, note); err != nil {
			st.State = "failed"
			st.Error = "cutover apply failed"
			m.upsertBlobMigrationStatus(st)
			return st, err
		}

		// Run a post-cutover delta pass over sourcePool.Primary after new writes have switched to
		// targetPool.Primary so any concurrent uploads that landed during Pass 1 are caught up.
		st.State = "catching_up"
		m.upsertBlobMigrationStatus(st)
		if deltaProg, deltaErr := bm.CopyAll(ctx, sourcePool.Primary, targetPool.Primary, req.ThrottleBytesPerSec, nil); deltaErr == nil {
			if deltaProg.CopiedObjects > st.BlobCopiedObjects {
				st.IncrementalCaughtUp = deltaProg.CopiedObjects - st.BlobCopiedObjects
				st.BlobCopiedObjects = deltaProg.CopiedObjects
				st.CopiedDocuments = deltaProg.CopiedObjects
			}
			if deltaProg.CopiedBytes > st.BlobCopiedBytes {
				st.BlobCopiedBytes = deltaProg.CopiedBytes
			}
		}
	}

	doneMs := clock.Now(m.clock).UTC().UnixMilli()
	st.State = "completed"
	st.CompletedAt = doneMs
	st.UpdatedAt = doneMs
	if !req.CopyOnly {
		st.CanRollback = true
		st.RollbackDeadline = doneMs + int64((10 * time.Minute).Milliseconds())
	}
	m.upsertBlobMigrationStatus(st)
	return st, nil
}

func (m *Manager) upsertBlobMigrationStatus(st storageport.MigrationStatus) {
	m.govMu.Lock()
	defer m.govMu.Unlock()
	for i := range m.blobMigrations {
		if m.blobMigrations[i].ID == st.ID {
			m.blobMigrations[i] = st
			return
		}
	}
	m.blobMigrations = append([]storageport.MigrationStatus{st}, m.blobMigrations...)
	if len(m.blobMigrations) > 50 {
		m.blobMigrations = m.blobMigrations[:50]
	}
}

func (m *Manager) controlBlobMigration(ctx context.Context, id string, action storageport.MigrationAction, actor string) (storageport.MigrationStatus, bool, error) {
	m.govMu.RLock()
	var found *storageport.MigrationStatus
	for i := range m.blobMigrations {
		if m.blobMigrations[i].ID == id {
			cp := m.blobMigrations[i]
			found = &cp
			break
		}
	}
	m.govMu.RUnlock()
	if found == nil {
		return storageport.MigrationStatus{}, false, nil
	}
	if action != storageport.MigrationRollback {
		return *found, true, fmt.Errorf("%w: blob migration %q is already finalized", storageport.ErrMigrationConflict, id)
	}
	nowMs := clock.Now(m.clock).UTC().UnixMilli()
	if !found.CanRollback || (found.RollbackDeadline > 0 && nowMs > found.RollbackDeadline) {
		return *found, true, fmt.Errorf("%w: rollback window expired for blob migration %q", storageport.ErrMigrationConflict, id)
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()
	latest := m.router.Snapshot()
	next := latest.Clone()
	if found.ScopeKind == "role" && found.Target == storageport.RoleBlob {
		next.Bindings.Blob = found.SourceStoreID
	} else if found.ScopeKind == "domain_blob" {
		if next.Bindings.DomainBlobs == nil {
			next.Bindings.DomainBlobs = map[string]string{}
		}
		next.Bindings.DomainBlobs[found.Target] = found.SourceStoreID
	}
	if err := next.Validate(); err != nil {
		return *found, true, err
	}
	note := fmt.Sprintf("rollback blob migration %s (%s:%s -> %s)", found.ID, found.ScopeKind, found.Target, found.SourceStoreID)
	if err := m.persistAndApplyLocked(ctx, next, &latest.Version, actor, note); err != nil {
		return *found, true, err
	}
	found.State = "rolled_back"
	found.CanRollback = false
	found.UpdatedAt = nowMs
	m.upsertBlobMigrationStatus(*found)
	return *found, true, nil
}
