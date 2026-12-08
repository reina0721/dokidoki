package coord

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

const (
	defaultMigrationBatchSize = 256
	maxMigrationHistory       = 200
)

// DataMigrator orchestrates live cross-engine and cross-instance DataStore migrations.
type DataMigrator struct {
	coord     *Coordinator
	batchSize int

	mu      sync.RWMutex
	active  map[string]bool
	history map[string]storageport.MigrationStatus
	order   []string
}

var _ storageport.MigrationExecutor = (*DataMigrator)(nil)

func newDataMigrator(c *Coordinator) *DataMigrator {
	return &DataMigrator{
		coord:     c,
		batchSize: defaultMigrationBatchSize,
		active:    map[string]bool{},
		history:   map[string]storageport.MigrationStatus{},
	}
}

type migrationCollection struct {
	owner string
	spec  datastoreport.CollectionSpec
}

type migrationPlan struct {
	slots       []*scopeSlot
	collections []migrationCollection
}

// HasPersistedData reports whether any collection belonging to scopes matching
// (scopeKind, target) currently holds at least one document.
func (m *DataMigrator) HasPersistedData(ctx context.Context, scopeKind, target string) (bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	scopeKind, target, err := normalizeMigrationTarget(scopeKind, target)
	if err != nil {
		return false, err
	}

	top := m.coord.router.Snapshot()
	plan := m.resolveMigrationPlan(top, scopeKind, target)
	if len(plan.collections) == 0 {
		return false, nil
	}

	slotByOwner := make(map[string]*scopeSlot, len(plan.slots))
	for _, slot := range plan.slots {
		slotByOwner[slot.owner] = slot
	}

	for _, mc := range plan.collections {
		slot := slotByOwner[mc.owner]
		if slot == nil {
			continue
		}
		gen, err := slot.acquire()
		if err != nil {
			if errors.Is(err, datastoreport.ErrUnavailable) {
				continue
			}
			return false, err
		}
		count, countErr := gen.backend.Collection(mc.owner, mc.spec.Name).Count(ctx, datastoreport.All())
		gen.release()
		if countErr != nil {
			return false, fmt.Errorf("count collection %q (%s): %w", mc.spec.Name, mc.owner, countErr)
		}
		if count > 0 {
			return true, nil
		}
	}
	return false, nil
}

// ExecuteMigration runs the full live migration state machine:
// pending -> preparing -> copying -> freezing -> verifying -> cutting_over -> completed (or failed).
func (m *DataMigrator) ExecuteMigration(
	ctx context.Context,
	req storageport.MigrationRequest,
	sourceStoreID, actor string,
	onCutover func(ctx context.Context) error,
) (storageport.MigrationStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.MigrationStatus{}, err
	}
	if m.coord.quiescing.Load() || m.coord.admissionStopped.Load() {
		return storageport.MigrationStatus{}, datastoreport.ErrUnavailable
	}

	scopeKind, target, err := normalizeMigrationTarget(req.ScopeKind, req.Target)
	if err != nil {
		return storageport.MigrationStatus{}, err
	}
	targetStoreID := strings.TrimSpace(req.TargetStoreID)
	if targetStoreID == "" {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: targetStoreId is required", storageport.ErrInvalidStorageState)
	}
	sourceStoreID = strings.TrimSpace(sourceStoreID)

	conflictKey := scopeKind + ":" + target
	now := m.coord.now().UnixMilli()
	status := storageport.MigrationStatus{
		ID:             datastoreport.NewID(),
		ScopeKind:      scopeKind,
		Target:         target,
		SourceStoreID:  sourceStoreID,
		TargetStoreID:  targetStoreID,
		CopyOnly:       req.CopyOnly,
		State:          "pending",
		ActorAccountID: strings.TrimSpace(actor),
		StartedAt:      now,
		UpdatedAt:      now,
	}

	m.mu.Lock()
	if m.active[conflictKey] {
		m.mu.Unlock()
		return storageport.MigrationStatus{}, fmt.Errorf("%w: %s", storageport.ErrMigrationConflict, conflictKey)
	}
	m.active[conflictKey] = true
	m.recordStatusLocked(status)
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		delete(m.active, conflictKey)
		m.mu.Unlock()
	}()

	fail := func(cause error) (storageport.MigrationStatus, error) {
		ts := m.coord.now().UnixMilli()
		status.State = "failed"
		status.Error = cause.Error()
		status.UpdatedAt = ts
		status.CompletedAt = ts
		m.saveStatus(status)
		return status, cause
	}

	top := m.coord.router.Snapshot()
	plan := m.resolveMigrationPlan(top, scopeKind, target)
	status.TotalCollections = len(plan.collections)

	if sourceStoreID == "" {
		sourceStoreID = m.inferSourceStoreID(top, plan, scopeKind, target)
		status.SourceStoreID = sourceStoreID
	}
	if sourceStoreID == "" {
		return fail(fmt.Errorf("%w: unable to resolve source store for %s:%s", storageport.ErrStoreNotFound, scopeKind, target))
	}
	if sourceStoreID == targetStoreID {
		return fail(fmt.Errorf("%w: source and target store %q must differ", storageport.ErrInvalidStorageState, sourceStoreID))
	}

	targetEP, ok := top.Stores[targetStoreID]
	if !ok {
		return fail(fmt.Errorf("%w: target store %q", storageport.ErrStoreNotFound, targetStoreID))
	}
	if !storageport.IsDataStoreKind(targetEP.Kind) {
		return fail(fmt.Errorf("%w: target store %q has non-datastore kind %s", storageport.ErrEngineIncompatible, targetStoreID, targetEP.Kind))
	}

	// Stage 1: preparing — open or reuse source and target backends, Ping, and EnsureCollection.
	status.State = "preparing"
	status.UpdatedAt = m.coord.now().UnixMilli()
	m.saveStatus(status)

	sourceBackend, releaseSource, err := m.acquireBackendForStore(ctx, top, sourceStoreID, plan.slots)
	if err != nil {
		return fail(fmt.Errorf("acquire source store %q: %w", sourceStoreID, err))
	}
	defer releaseSource()

	targetBackend, releaseTarget, err := m.acquireBackendForStore(ctx, top, targetStoreID, nil)
	if err != nil {
		return fail(fmt.Errorf("acquire target store %q: %w", targetStoreID, err))
	}
	targetReleased := false
	releaseTargetOnce := func() {
		if !targetReleased {
			targetReleased = true
			releaseTarget()
		}
	}
	defer releaseTargetOnce()

	if err := targetBackend.Ping(ctx); err != nil {
		return fail(fmt.Errorf("ping target store %q: %w", targetStoreID, err))
	}
	for _, mc := range plan.collections {
		if err := targetBackend.EnsureCollection(ctx, mc.spec); err != nil {
			return fail(fmt.Errorf("prepare target collection %q: %w", mc.spec.Name, err))
		}
	}

	// Stage 2: copying — stream documents in batches from source to target.
	status.State = "copying"
	status.UpdatedAt = m.coord.now().UnixMilli()
	m.saveStatus(status)

	var copied int64
	for idx, mc := range plan.collections {
		err := sourceBackend.ScanCollection(ctx, mc.spec.Name, m.batchSize, func(batch []datastoreport.RawDoc) error {
			if len(batch) == 0 {
				return nil
			}
			if err := targetBackend.UpsertRawBatch(ctx, mc.spec.Name, batch); err != nil {
				return err
			}
			copied += int64(len(batch))
			status.CopiedDocuments = copied
			status.UpdatedAt = m.coord.now().UnixMilli()
			m.saveStatus(status)
			return nil
		})
		if err != nil {
			return fail(fmt.Errorf("copy collection %q: %w", mc.spec.Name, err))
		}
		status.CompletedCollections = idx + 1
		status.UpdatedAt = m.coord.now().UnixMilli()
		m.saveStatus(status)
	}

	// Stage 3: freezing — block new writes on matching scopes and wait for in-flight writes.
	status.State = "freezing"
	status.UpdatedAt = m.coord.now().UnixMilli()
	m.saveStatus(status)

	frozen := make([]*scopeSlot, 0, len(plan.slots))
	unfreezeAll := func() {
		for i := len(frozen) - 1; i >= 0; i-- {
			frozen[i].unfreezeWrites()
		}
		frozen = nil
	}
	defer unfreezeAll()

	for _, slot := range plan.slots {
		if err := slot.freezeWrites(ctx); err != nil {
			return fail(fmt.Errorf("freeze writes for scope %q: %w", slot.owner, err))
		}
		frozen = append(frozen, slot)
	}

	// Stage 4: verifying — perform final delta sync and deterministic SHA-256 verification.
	status.State = "verifying"
	status.UpdatedAt = m.coord.now().UnixMilli()
	m.saveStatus(status)

	for _, mc := range plan.collections {
		liveIDs := map[string]struct{}{}
		err := sourceBackend.ScanCollection(ctx, mc.spec.Name, m.batchSize, func(batch []datastoreport.RawDoc) error {
			for _, doc := range batch {
				liveIDs[doc.ID] = struct{}{}
			}
			if len(batch) == 0 {
				return nil
			}
			return targetBackend.UpsertRawBatch(ctx, mc.spec.Name, batch)
		})
		if err != nil {
			return fail(fmt.Errorf("delta sync collection %q: %w", mc.spec.Name, err))
		}
		if err := m.pruneDeletedTargetDocs(ctx, targetBackend, mc, liveIDs); err != nil {
			return fail(fmt.Errorf("prune stale target docs in %q: %w", mc.spec.Name, err))
		}
	}

	colNames := make([]string, 0, len(plan.collections))
	for _, mc := range plan.collections {
		colNames = append(colNames, mc.spec.Name)
	}
	slices.Sort(colNames)

	sourceHash, sourceCount, err := computeCollectionsChecksum(ctx, sourceBackend, colNames, m.batchSize)
	if err != nil {
		return fail(fmt.Errorf("checksum source store %q: %w", sourceStoreID, err))
	}
	targetHash, targetCount, err := computeCollectionsChecksum(ctx, targetBackend, colNames, m.batchSize)
	if err != nil {
		return fail(fmt.Errorf("checksum target store %q: %w", targetStoreID, err))
	}
	if sourceCount != targetCount || sourceHash != targetHash {
		return fail(fmt.Errorf(
			"migration verification mismatch: source(count=%d, sha256=%s) != target(count=%d, sha256=%s)",
			sourceCount, sourceHash, targetCount, targetHash,
		))
	}
	status.VerifiedChecksum = sourceHash
	status.CopiedDocuments = sourceCount
	status.UpdatedAt = m.coord.now().UnixMilli()
	m.saveStatus(status)

	// Release any temporary target handle before cutover so file-backed engines
	// (such as SQLite) do not hold duplicate handles while EpochPool warms up.
	releaseTargetOnce()

	// Stage 5: cutting_over — invoke caller's cutover callback while writes remain frozen.
	if !req.CopyOnly {
		status.State = "cutting_over"
		status.UpdatedAt = m.coord.now().UnixMilli()
		m.saveStatus(status)

		if onCutover != nil {
			if err := onCutover(ctx); err != nil {
				return fail(fmt.Errorf("migration cutover failed: %w", err))
			}
		}
	}

	unfreezeAll()

	doneAt := m.coord.now().UnixMilli()
	status.State = "completed"
	status.UpdatedAt = doneAt
	status.CompletedAt = doneAt
	m.saveStatus(status)
	return status, nil
}

// GetMigration looks up one migration status by ID.
func (m *DataMigrator) GetMigration(ctx context.Context, id string) (storageport.MigrationStatus, bool, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return storageport.MigrationStatus{}, false, err
		}
	}
	m.mu.RLock()
	st, ok := m.history[strings.TrimSpace(id)]
	m.mu.RUnlock()
	return st, ok, nil
}

// ListMigrations returns recent migrations newest-first, capped to limit when limit > 0.
func (m *DataMigrator) ListMigrations(ctx context.Context, limit int) ([]storageport.MigrationStatus, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	m.mu.RLock()
	items := make([]storageport.MigrationStatus, 0, len(m.history))
	for _, st := range m.history {
		items = append(items, st)
	}
	m.mu.RUnlock()

	slices.SortFunc(items, func(a, b storageport.MigrationStatus) int {
		return cmp.Or(
			cmp.Compare(b.StartedAt, a.StartedAt),
			strings.Compare(b.ID, a.ID),
		)
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (m *DataMigrator) saveStatus(st storageport.MigrationStatus) {
	m.mu.Lock()
	m.recordStatusLocked(st)
	m.mu.Unlock()
}

func (m *DataMigrator) recordStatusLocked(st storageport.MigrationStatus) {
	if _, exists := m.history[st.ID]; !exists {
		m.order = append(m.order, st.ID)
	}
	m.history[st.ID] = st

	// Evict oldest terminal entries when bounded history capacity is exceeded.
	if len(m.history) <= maxMigrationHistory {
		return
	}
	kept := make([]string, 0, len(m.order))
	for _, id := range m.order {
		if len(m.history) <= maxMigrationHistory {
			kept = append(kept, id)
			continue
		}
		entry, ok := m.history[id]
		if !ok {
			continue
		}
		if entry.State == "completed" || entry.State == "failed" {
			delete(m.history, id)
			continue
		}
		kept = append(kept, id)
	}
	m.order = kept
}

func normalizeMigrationTarget(scopeKind, target string) (string, string, error) {
	k := strings.ToLower(strings.TrimSpace(scopeKind))
	t := strings.TrimSpace(target)
	if t == "" {
		return "", "", fmt.Errorf("%w: migration target is required", storageport.ErrInvalidStorageState)
	}
	switch k {
	case "extension", "group", "role":
		return k, t, nil
	default:
		return "", "", fmt.Errorf("%w: unsupported migration scopeKind %q", storageport.ErrInvalidStorageState, scopeKind)
	}
}

func (m *DataMigrator) resolveMigrationPlan(top storageport.Topology, scopeKind, target string) migrationPlan {
	m.coord.mu.RLock()
	owners := slices.Sorted(maps.Keys(m.coord.slots))
	slots := make([]*scopeSlot, 0, len(owners))
	for _, owner := range owners {
		slot := m.coord.slots[owner]
		if scopeMatchesTarget(top, slot.snapshotScope(), scopeKind, target) {
			slots = append(slots, slot)
		}
	}
	m.coord.mu.RUnlock()

	schemas := m.coord.schemaList()
	seenCol := map[string]bool{}
	var cols []migrationCollection
	for _, sc := range schemas {
		if !scopeMatchesTarget(top, sc.Scope, scopeKind, target) {
			continue
		}
		owner := scopeOwner(sc.Scope)
		for _, colSpec := range sc.Spec.Collections {
			if seenCol[colSpec.Name] {
				continue
			}
			seenCol[colSpec.Name] = true
			cols = append(cols, migrationCollection{
				owner: owner,
				spec:  colSpec,
			})
		}
	}

	return migrationPlan{
		slots:       slots,
		collections: cols,
	}
}

func scopeMatchesTarget(top storageport.Topology, scope spi.ConsumerScope, scopeKind, target string) bool {
	owner := scopeOwner(scope)
	group := strings.TrimSpace(scope.Group)

	switch scopeKind {
	case "extension":
		return owner == target || strings.TrimSpace(scope.ManifestID) == target || strings.TrimSpace(scope.UnitID) == target
	case "group":
		if group != target {
			return false
		}
		// Extensions with an explicit per-extension binding override do not migrate with the group binding.
		if top.Bindings.Extensions[scope.ManifestID] != "" {
			return false
		}
		return true
	case "role":
		switch target {
		case storageport.RoleJobs:
			return owner == "system.jobs" || owner == "system.eventbus"
		case storageport.RoleAudit:
			return owner == "system.auditstore"
		case storageport.RoleDefault:
			switch owner {
			case "system.datastore":
				return true
			case "system.jobs", "system.eventbus":
				return top.Bindings.Jobs == ""
			case "system.auditstore":
				return top.Bindings.Audit == ""
			default:
				if top.Bindings.Extensions[scope.ManifestID] != "" {
					return false
				}
				if group != "" && top.Bindings.Groups[group] != "" {
					return false
				}
				return true
			}
		default:
			return false
		}
	default:
		return false
	}
}

func (m *DataMigrator) inferSourceStoreID(top storageport.Topology, plan migrationPlan, scopeKind, target string) string {
	for _, slot := range plan.slots {
		if g := slot.active.Load(); g != nil && g.endpoint.ID != "" {
			return g.endpoint.ID
		}
	}
	switch scopeKind {
	case "extension":
		if ep, err := top.ResolveExtension(target, "", storageport.KindRelational, storageport.KindDocument); err == nil {
			return ep.ID
		}
	case "group":
		if id := top.Bindings.Groups[target]; id != "" {
			return id
		}
		return top.Bindings.Default
	case "role":
		if ep, ok := top.ResolveRole(target); ok {
			return ep.ID
		}
	}
	return ""
}

func (m *DataMigrator) acquireBackendForStore(
	ctx context.Context,
	top storageport.Topology,
	storeID string,
	hintSlots []*scopeSlot,
) (datastoreport.Backend, func(), error) {
	// Prefer an active poolGeneration referenced by hintSlots matching storeID.
	for _, slot := range hintSlots {
		g := slot.active.Load()
		if g != nil && g.endpoint.ID == storeID && g.acquire() {
			return g.backend, g.release, nil
		}
	}

	// Next check coordinator's deduplicated active pool map.
	m.coord.mu.RLock()
	activeGen := m.coord.activeByStore[storeID]
	m.coord.mu.RUnlock()
	if activeGen != nil && activeGen.acquire() {
		if ep, ok := top.Stores[storeID]; !ok || endpointEqual(activeGen.endpoint, ep) {
			return activeGen.backend, activeGen.release, nil
		}
		activeGen.release()
	}

	// Otherwise open a temporary backend handle for storeID via the registered driver plugin.
	ep, ok := top.Stores[storeID]
	if !ok {
		return nil, func() {}, fmt.Errorf("%w: store %q", storageport.ErrStoreNotFound, storeID)
	}
	plugin, ok := m.coord.drivers.Lookup(ep.Driver)
	if !ok {
		return nil, func() {}, fmt.Errorf("datastore driver %q is not registered for store %q", ep.Driver, storeID)
	}
	backend, err := plugin.Open(ctx, ep.Clone())
	if err != nil {
		return nil, func() {}, err
	}
	if backend == nil {
		return nil, func() {}, fmt.Errorf("datastore driver %q returned nil backend for store %q", ep.Driver, storeID)
	}
	release := func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), m.coord.closeTimeout)
		defer cancel()
		_ = backend.Close(closeCtx) // best-effort close of temporary migration backend after transfer completes
	}
	return backend, release, nil
}

func (m *DataMigrator) pruneDeletedTargetDocs(
	ctx context.Context,
	target datastoreport.Backend,
	mc migrationCollection,
	liveIDs map[string]struct{},
) error {
	var staleIDs []string
	err := target.ScanCollection(ctx, mc.spec.Name, m.batchSize, func(batch []datastoreport.RawDoc) error {
		for _, doc := range batch {
			if _, alive := liveIDs[doc.ID]; !alive {
				staleIDs = append(staleIDs, doc.ID)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(staleIDs) == 0 {
		return nil
	}
	pk := mc.spec.PrimaryKey
	if pk == "" {
		pk = "_id"
	}
	_, err = target.Collection(mc.owner, mc.spec.Name).DeleteMany(ctx, datastoreport.In(pk, staleIDs))
	return err
}

func computeCollectionsChecksum(
	ctx context.Context,
	backend datastoreport.Backend,
	sortedCollections []string,
	batchSize int,
) (string, int64, error) {
	hasher := sha256.New()
	var total int64

	for _, colName := range sortedCollections {
		var docs []datastoreport.RawDoc
		err := backend.ScanCollection(ctx, colName, batchSize, func(batch []datastoreport.RawDoc) error {
			docs = append(docs, batch...)
			return nil
		})
		if err != nil {
			return "", 0, fmt.Errorf("scan collection %q: %w", colName, err)
		}
		slices.SortFunc(docs, func(a, b datastoreport.RawDoc) int {
			return strings.Compare(a.ID, b.ID)
		})

		_, _ = hasher.Write([]byte("collection:"))
		_, _ = hasher.Write([]byte(colName))
		_, _ = hasher.Write([]byte{'\n'})

		for _, rawDoc := range docs {
			canonical, err := datastoreport.MarshalCanonicalJSON(rawDoc.Doc)
			if err != nil {
				return "", 0, fmt.Errorf("marshal canonical JSON for %s/%s: %w", colName, rawDoc.ID, err)
			}
			_, _ = hasher.Write([]byte(rawDoc.ID))
			_, _ = hasher.Write([]byte{0})
			_, _ = hasher.Write(canonical)
			if rawDoc.ExpiresAt != nil {
				_, _ = hasher.Write([]byte{0})
				_, _ = hasher.Write([]byte(rawDoc.ExpiresAt.UTC().Format(time.RFC3339Nano)))
			}
			_, _ = hasher.Write([]byte{'\n'})
			total++
		}
	}
	return hex.EncodeToString(hasher.Sum(nil)), total, nil
}
