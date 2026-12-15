package topology

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

// UpsertPool creates or updates a virtual StoragePool (primary/read-replicas or hot/cold tiers)
// after validating member existence, kind compatibility, and stateless_ha locality rules.
func (m *Manager) UpsertPool(ctx context.Context, pool storageport.StoragePool, expectedVersion *int64, actor, note string) (storageport.TopologyView, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.TopologyView{}, err
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()

	cp := pool.Clone()
	cp.ID = strings.TrimSpace(cp.ID)
	cp.Primary = strings.TrimSpace(cp.Primary)
	cp.ColdStoreID = strings.TrimSpace(cp.ColdStoreID)
	cp.FallbackReadStoreID = strings.TrimSpace(cp.FallbackReadStoreID)
	if cp.ID == "" {
		return storageport.TopologyView{}, fmt.Errorf("%w: pool ID is required", storageport.ErrInvalidStorageState)
	}

	cur := m.router.Snapshot()
	if _, clashesWithStore := cur.Stores[cp.ID]; clashesWithStore {
		return storageport.TopologyView{}, fmt.Errorf("%w: pool ID %q conflicts with existing physical store ID", storageport.ErrInvalidStorageState, cp.ID)
	}
	if cp.Kind == "" {
		if prim, ok := cur.Stores[cp.Primary]; ok {
			cp.Kind = prim.Kind
		}
	}

	next := cur.Clone()
	if next.Pools == nil {
		next.Pools = map[string]storageport.StoragePool{}
	}
	next.Pools[cp.ID] = cp

	if err := next.Validate(); err != nil {
		return storageport.TopologyView{}, err
	}
	if err := validateBindingKinds(next); err != nil {
		return storageport.TopologyView{}, err
	}
	if err := m.persistAndApplyLocked(ctx, next, expectedVersion, actor, note); err != nil {
		return storageport.TopologyView{}, err
	}
	return m.RedactedView(), nil
}

// DeletePool removes an unreferenced virtual StoragePool.
func (m *Manager) DeletePool(ctx context.Context, poolID string, expectedVersion *int64, actor, note string) (storageport.TopologyView, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.TopologyView{}, err
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()

	id := strings.TrimSpace(poolID)
	if id == "" {
		return storageport.TopologyView{}, fmt.Errorf("%w: pool ID is required", storageport.ErrInvalidStorageState)
	}
	cur := m.router.Snapshot()
	if len(cur.Pools) == 0 {
		return storageport.TopologyView{}, fmt.Errorf("%w: pool %q", storageport.ErrStoreNotFound, id)
	}
	if _, exists := cur.Pools[id]; !exists {
		return storageport.TopologyView{}, fmt.Errorf("%w: pool %q", storageport.ErrStoreNotFound, id)
	}
	if usedBy := poolBindingRefs(cur.Bindings, id); len(usedBy) > 0 {
		return storageport.TopologyView{}, fmt.Errorf("%w: pool %q is referenced by %s", storageport.ErrStoreInUse, id, strings.Join(usedBy, ", "))
	}

	next := cur.Clone()
	delete(next.Pools, id)
	if err := next.Validate(); err != nil {
		return storageport.TopologyView{}, err
	}
	if err := m.persistAndApplyLocked(ctx, next, expectedVersion, actor, note); err != nil {
		return storageport.TopologyView{}, err
	}
	return m.RedactedView(), nil
}

func poolBindingRefs(b storageport.Bindings, poolID string) []string {
	var used []string
	check := func(slot, target string) {
		if strings.TrimSpace(target) == poolID {
			used = append(used, slot)
		}
	}
	check(storageport.RoleConfig, b.Config)
	check(storageport.RoleAudit, b.Audit)
	check(storageport.RoleJobs, b.Jobs)
	check(storageport.RoleBlob, b.Blob)
	check(storageport.RoleCache, b.Cache)
	check(storageport.RoleRateLimit, b.RateLimit)
	check(storageport.RolePubSub, b.PubSub)
	check(storageport.RoleSearch, b.Search)
	check(storageport.RoleDefault, b.Default)
	for k, v := range b.Groups {
		check("groups."+k, v)
	}
	for k, v := range b.Extensions {
		check("extensions."+k, v)
	}
	for k, v := range b.DomainBlobs {
		check("domainBlobs."+k, v)
	}
	for k, v := range b.DomainSearch {
		check("domainSearch."+k, v)
	}
	slices.Sort(used)
	return used
}

// MigrateControlStore performs an online control-plane ConfigStore migration (e.g., from default
// local SQLite control.db to remote PostgreSQL or MongoDB), persists the cross-process 0600
// <DATA_DIR>/bootstrap.json beacon for all 11 backend binaries, and rebinds DynamicRouter.
func (m *Manager) MigrateControlStore(ctx context.Context, req storageport.ControlMigrationRequest, actor string) (storageport.ControlMigrationResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.ControlMigrationResult{}, err
	}
	kc, ok := m.admin.(runtimecfg.KeyringController)
	if !ok || kc == nil {
		return storageport.ControlMigrationResult{}, fmt.Errorf("%w: control store does not support live backend migration", storageport.ErrInvalidStorageState)
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()

	candidate := req.TargetEndpoint.Clone()
	if strings.TrimSpace(candidate.ID) == "" {
		candidate.ID = "control_remote"
	}
	normalized, err := normalizeEndpoint(candidate)
	if err != nil {
		return storageport.ControlMigrationResult{}, err
	}
	if !storageport.IsDataStoreKind(normalized.Kind) {
		return storageport.ControlMigrationResult{}, fmt.Errorf("%w: control store requires relational or document engine, got %s", storageport.ErrEngineIncompatible, normalized.Kind)
	}

	cur := m.router.Snapshot()
	if cur.ClusterMode == storageport.ClusterStatelessHA && normalized.Locality == storageport.LocalityEmbeddedLocal {
		return storageport.ControlMigrationResult{}, fmt.Errorf("%w: control store %q cannot use embedded_local in stateless_ha mode", storageport.ErrClusterLocalStore, normalized.ID)
	}
	if existing, exists := cur.Stores[normalized.ID]; exists && normalizeDriverKey(existing.Driver) == normalizeDriverKey(normalized.Driver) {
		normalized = mergePreservedSecrets(normalized, existing)
	}

	prevID := m.bootstrapConfigID(cur)
	note := strings.TrimSpace(req.ChangeNote)
	if note == "" {
		note = fmt.Sprintf("migrate control-plane config store %s -> %s (%s)", prevID, normalized.ID, normalized.Driver)
	}

	migratedNS, migratedFlags, err := kc.MigrateBackend(ctx, normalized, actor, note)
	if err != nil {
		return storageport.ControlMigrationResult{}, err
	}

	now := clock.Now(m.clock).UTC().UnixMilli()
	activeKeyID, _, _ := kc.KeyringInfo()
	beaconPath := BeaconPath(m.mutator.DataDir())
	if err := WriteBeaconAtomic(m.mutator.DataDir(), storageport.BootstrapBeacon{
		Version:         BeaconFormatVersion,
		ClusterMode:     cur.ClusterMode,
		ControlEndpoint: normalized,
		ActiveKeyID:     activeKeyID,
		UpdatedBy:       strings.TrimSpace(actor),
		UpdatedAt:       now,
	}); err != nil {
		return storageport.ControlMigrationResult{}, fmt.Errorf("persist control bootstrap beacon: %w", err)
	}

	if err := m.mutator.RebindBootstrapConfig(normalized); err != nil {
		return storageport.ControlMigrationResult{}, err
	}

	// Sync the updated topology document into the newly active ConfigStore backend so all processes
	// and future restarts observe a consistent system.topology snapshot.
	updatedTop := m.router.Snapshot()
	if values, encErr := encodeTopologyValues(updatedTop); encErr == nil {
		_, _ = m.admin.PutNamespace(ctx, Namespace, values, runtimecfg.PutNamespaceOptions{
			ActorAccountID: strings.TrimSpace(actor),
			ChangeNote:     note,
		})
	}

	redactedView := m.router.RedactedView()
	targetSummary := normalized.Path
	for _, s := range redactedView.Stores {
		if s.ID == normalized.ID && s.Target != "" {
			targetSummary = s.Target
			break
		}
	}

	return storageport.ControlMigrationResult{
		PreviousStoreID:    prevID,
		ActiveStoreID:      normalized.ID,
		ActiveDriver:       normalized.Driver,
		ActiveTarget:       targetSummary,
		MigratedNamespaces: migratedNS,
		MigratedFlags:      migratedFlags,
		BeaconPath:         beaconPath,
		SwitchedAt:         now,
	}, nil
}

// KeyringStatus inspects the active and loaded envelope encryption keys of the control plane.
func (m *Manager) KeyringStatus(ctx context.Context) (storageport.KeyringStatus, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return storageport.KeyringStatus{}, err
		}
	}
	kc, ok := m.admin.(runtimecfg.KeyringController)
	if !ok || kc == nil {
		return storageport.KeyringStatus{}, fmt.Errorf("%w: control store keyring controller unavailable", storageport.ErrInvalidStorageState)
	}
	activeID, loadedIDs, rotatedAt := kc.KeyringInfo()
	encCount := 0
	for _, spec := range m.admin.ListSchemas() {
		for _, f := range spec.Fields {
			if f.Sensitive {
				encCount++
				break
			}
		}
	}
	return storageport.KeyringStatus{
		ActiveKeyID:         activeID,
		LoadedKeyIDs:        loadedIDs,
		EncryptedNamespaces: encCount,
		LastRotatedAt:       rotatedAt,
	}, nil
}

// RotateMasterKey rotates the envelope master key online, re-encrypts all sensitive fields in
// ConfigStore, and refreshes activeKeyId in bootstrap.json when present.
func (m *Manager) RotateMasterKey(ctx context.Context, newKeyID string, actor, note string) (storageport.KeyRotationResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.KeyRotationResult{}, err
	}
	kc, ok := m.admin.(runtimecfg.KeyringController)
	if !ok || kc == nil {
		return storageport.KeyRotationResult{}, fmt.Errorf("%w: control store keyring controller unavailable", storageport.ErrInvalidStorageState)
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()

	prevID, loadedIDs, _ := kc.KeyringInfo()
	if m.router.ClusterMode() == storageport.ClusterStatelessHA {
		candidateID := strings.TrimSpace(newKeyID)
		if candidateID == "" || !slices.Contains(loadedIDs, candidateID) {
			return storageport.KeyRotationResult{}, fmt.Errorf("%w: stateless_ha rejects volatile single-node RAM key generation; pre-distribute a shared CONFIG_MASTER_KEY ring or external KMS key across all replicas before rotating", storageport.ErrInvalidStorageState)
		}
	}
	reencrypted, err := kc.RotateKey(ctx, newKeyID, "", actor, note)
	if err != nil {
		return storageport.KeyRotationResult{}, err
	}
	activeID, _, rotatedAt := kc.KeyringInfo()
	if rotatedAt <= 0 {
		rotatedAt = clock.Now(m.clock).UTC().UnixMilli()
	}
	if beacon, exists, bErr := ReadBeacon(m.mutator.DataDir()); bErr == nil && exists {
		beacon.ActiveKeyID = activeID
		beacon.UpdatedBy = strings.TrimSpace(actor)
		beacon.UpdatedAt = rotatedAt
		_ = WriteBeaconAtomic(m.mutator.DataDir(), beacon)
	}
	return storageport.KeyRotationResult{
		PreviousKeyID:    prevID,
		ActiveKeyID:      activeID,
		ReencryptedCount: reencrypted,
		RotatedAt:        rotatedAt,
	}, nil
}
