package coord

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"golang.org/x/time/rate"
)

const (
	defaultMigrationBatchSize = 256
	maxMigrationHistory       = 200
	defaultRollbackWindow     = 10 * time.Minute
)

type migrationControlHandle struct {
	paused      atomic.Bool
	canceled    atomic.Bool
	throttleBps atomic.Int64
	resumeCh    chan struct{}
	mu          sync.Mutex
	limiter     *rate.Limiter
}

func newMigrationControlHandle(bps int64) *migrationControlHandle {
	h := &migrationControlHandle{
		resumeCh: make(chan struct{}, 1),
	}
	h.setThrottle(bps)
	return h
}

func (h *migrationControlHandle) setThrottle(bps int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.throttleBps.Store(bps)
	if bps <= 0 {
		h.limiter = nil
		return
	}
	burst := int(max(bps/4, 64*1024))
	h.limiter = rate.NewLimiter(rate.Limit(bps), burst)
}

func (h *migrationControlHandle) waitBatch(ctx context.Context, approxBytes int) error {
	for h.paused.Load() {
		if h.canceled.Load() {
			return errors.New("migration canceled by operator")
		}
		select {
		case <-h.resumeCh:
		case <-time.After(100 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if h.canceled.Load() {
		return errors.New("migration canceled by operator")
	}
	h.mu.Lock()
	lim := h.limiter
	h.mu.Unlock()
	if lim != nil && approxBytes > 0 {
		remain := approxBytes
		burst := lim.Burst()
		for remain > 0 {
			chunk := min(remain, burst)
			if err := lim.WaitN(ctx, chunk); err != nil {
				return err
			}
			remain -= chunk
		}
	}
	return nil
}

// DataMigrator orchestrates live cross-engine and cross-instance DataStore migrations.
type DataMigrator struct {
	coord     *Coordinator
	batchSize int

	mu       sync.RWMutex
	active   map[string]bool
	controls map[string]*migrationControlHandle
	history  map[string]storageport.MigrationStatus
	order    []string
}

var _ storageport.MigrationExecutor = (*DataMigrator)(nil)

func newDataMigrator(c *Coordinator) *DataMigrator {
	return &DataMigrator{
		coord:     c,
		batchSize: defaultMigrationBatchSize,
		active:    map[string]bool{},
		controls:  map[string]*migrationControlHandle{},
		history:   map[string]storageport.MigrationStatus{},
	}
}

type migrationCollection struct {
	owner  string
	spec   datastoreport.CollectionSpec
	owners []string
}

type migrationPlan struct {
	slots       []*scopeSlot
	collections []migrationCollection
	sequences   map[string][]string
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
	for _, slot := range plan.slots {
		if names := plan.sequences[slot.owner]; len(names) > 0 {
			gen, err := slot.acquire()
			if err != nil {
				return false, err
			}
			found := false
			err = scanSequences(ctx, gen.backend, slot.owner, names, func(_ string, value int64) error { found = found || value > 0; return nil })
			gen.release()
			if err != nil || found {
				return found, err
			}
		}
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
		count, countErr := gen.backend.Collection(mc.owner, mc.spec.Name).Count(ctx, mc.filter())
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
		ID:                  datastoreport.NewID(),
		ScopeKind:           scopeKind,
		Target:              target,
		SourceStoreID:       sourceStoreID,
		TargetStoreID:       targetStoreID,
		CopyOnly:            req.CopyOnly,
		ShadowVerify:        req.ShadowVerify,
		IncludeBlobs:        req.IncludeBlobs,
		ThrottleBytesPerSec: req.ThrottleBytesPerSec,
		State:               "pending",
		ActorAccountID:      strings.TrimSpace(actor),
		StartedAt:           now,
		UpdatedAt:           now,
	}
	ctrl := newMigrationControlHandle(req.ThrottleBytesPerSec)

	m.mu.Lock()
	if m.coord.router.ClusterMode() == storageport.ClusterStatelessHA && strings.TrimSpace(req.ClusterFenceID) == "" {
		m.mu.Unlock()
		return storageport.MigrationStatus{}, storageport.ErrMigrationClusterUnsafe
	}
	if len(m.active) > 0 {
		m.mu.Unlock()
		return storageport.MigrationStatus{}, fmt.Errorf("%w: %s", storageport.ErrMigrationConflict, conflictKey)
	}
	m.active[conflictKey] = true
	m.controls[status.ID] = ctrl
	m.recordStatusLocked(status)
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		delete(m.active, conflictKey)
		delete(m.controls, status.ID)
		m.mu.Unlock()
	}()

	fail := func(cause error) (storageport.MigrationStatus, error) {
		ts := m.coord.now().UnixMilli()
		if ctrl.canceled.Load() {
			status.State = "canceled"
			status.Error = "migration canceled"
		} else {
			status.Error = "migration failed during " + status.State
			status.State = "failed"
		}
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
	srcPool, ok := top.ResolvePool(sourceStoreID)
	if !ok {
		return fail(fmt.Errorf("%w: source store %q", storageport.ErrStoreNotFound, sourceStoreID))
	}
	if !storageport.IsDataStoreKind(srcPool.Primary.Kind) {
		return fail(fmt.Errorf("%w: source store %q has non-datastore kind %s", storageport.ErrEngineIncompatible, sourceStoreID, srcPool.Primary.Kind))
	}
	targetPool, ok := top.ResolvePool(targetStoreID)
	if !ok {
		return fail(fmt.Errorf("%w: target store %q", storageport.ErrStoreNotFound, targetStoreID))
	}
	targetEP := targetPool.Primary
	if !storageport.IsDataStoreKind(targetEP.Kind) {
		return fail(fmt.Errorf("%w: target store %q has non-datastore kind %s", storageport.ErrEngineIncompatible, targetStoreID, targetEP.Kind))
	}
	if sourceStoreID == targetStoreID || srcPool.Primary.ID == targetEP.ID {
		return fail(fmt.Errorf("%w: source and target store %q must differ", storageport.ErrInvalidStorageState, sourceStoreID))
	}

	if len(plan.slots) == 0 {
		return fail(fmt.Errorf("%w: no active scope for %s", storageport.ErrInvalidStorageState, target))
	}
	for _, slot := range plan.slots {
		if g := slot.active.Load(); g == nil || (g.endpoint.ID != srcPool.Primary.ID && g.poolSpec.PoolID != sourceStoreID) {
			return fail(fmt.Errorf("%w: source changed for %s", storageport.ErrMigrationConflict, slot.owner))
		}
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
	if batch, ok := targetBackend.(datastoreport.CollectionBatchPreparer); ok {
		specs := make([]datastoreport.CollectionSpec, len(plan.collections))
		for i, mc := range plan.collections {
			specs[i] = mc.spec
		}
		if err := batch.EnsureCollections(ctx, specs); err != nil {
			return fail(fmt.Errorf("prepare target collections: %w", err))
		}
	} else {
		for _, mc := range plan.collections {
			if err := targetBackend.EnsureCollection(ctx, mc.spec); err != nil {
				return fail(fmt.Errorf("prepare target collection %q: %w", mc.spec.Name, err))
			}
		}
	}

	// Stage 2: copying — stream documents in batches from source to target.
	status.State = "copying"
	status.UpdatedAt = m.coord.now().UnixMilli()
	m.saveStatus(status)

	var copied int64
	for idx, mc := range plan.collections {
		err := mc.scan(ctx, sourceBackend, m.batchSize, func(batch []datastoreport.RawDoc) error {
			if len(batch) == 0 {
				return nil
			}
			approxBytes := len(batch) * 512
			if ctrl.paused.Load() {
				status.State = "paused"
				status.UpdatedAt = m.coord.now().UnixMilli()
				m.saveStatus(status)
			}
			if waitErr := ctrl.waitBatch(ctx, approxBytes); waitErr != nil {
				return waitErr
			}
			if status.State == "paused" {
				status.State = "copying"
			}
			if err := mc.upsert(ctx, targetBackend, batch); err != nil {
				return err
			}
			copied += int64(len(batch))
			status.CopiedDocuments = copied
			status.ThrottleBytesPerSec = ctrl.throttleBps.Load()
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

	if !req.CopyOnly {
		if err := m.finishCutover(ctx, plan, sourceBackend, targetBackend, &status, releaseTargetOnce, req.OnFreeze, onCutover); err != nil {
			return fail(err)
		}
	} else if err := plan.recoverSequences(ctx, m.coord, sourceBackend, targetBackend); err != nil {
		return fail(err)
	}

	doneAt := m.coord.now().UnixMilli()
	status.State = "completed"
	if !req.CopyOnly {
		status.CanRollback = true
		status.RollbackDeadline = doneAt + defaultRollbackWindow.Milliseconds()
	}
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

	plan := migrationPlan{slots: slots, sequences: map[string][]string{}}
	var selected []string
	for _, slot := range slots {
		selected = append(selected, slot.owner)
	}
	seen := map[string]bool{}
	for _, sc := range m.coord.schemaList() {
		owner := scopeOwner(sc.Scope)
		match := scopeMatchesTarget(top, sc.Scope, scopeKind, target)
		if match && len(sc.Spec.SequencePrefixes) > 0 {
			plan.sequences[owner] = append(plan.sequences[owner], sc.Spec.SequencePrefixes...)
		}
		for _, spec := range sc.Spec.Collections {
			if seen[spec.Name] {
				continue
			}
			mc := migrationCollection{owner: owner, spec: spec}
			if spec.OwnerField != "" && len(selected) > 0 {
				mc.owner = selected[0]
				mc.owners = selected
			} else if !match {
				continue
			}
			seen[spec.Name] = true
			plan.collections = append(plan.collections, mc)
		}
	}
	return plan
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
		if g := slot.active.Load(); g != nil {
			if g.poolSpec.PoolID != "" {
				return g.poolSpec.PoolID
			}
			if g.endpoint.ID != "" {
				return g.endpoint.ID
			}
		}
	}
	switch scopeKind {
	case "extension":
		if id := top.Bindings.Extensions[target]; id != "" {
			if _, ok := top.ResolvePool(id); ok {
				return id
			}
		}
		if ep, err := top.ResolveExtension(target, "", storageport.KindRelational, storageport.KindDocument); err == nil {
			return ep.ID
		}
	case "group":
		if id := top.Bindings.Groups[target]; id != "" {
			return id
		}
		return top.Bindings.Default
	case "role":
		switch target {
		case storageport.RoleAudit:
			if top.Bindings.Audit != "" {
				return top.Bindings.Audit
			}
			return top.Bindings.Default
		case storageport.RoleJobs:
			if top.Bindings.Jobs != "" {
				return top.Bindings.Jobs
			}
			return top.Bindings.Default
		case storageport.RoleDefault:
			if top.Bindings.Default != "" {
				return top.Bindings.Default
			}
		}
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
	resolvedPool, ok := top.ResolvePool(storeID)
	if !ok {
		return nil, func() {}, fmt.Errorf("%w: store %q", storageport.ErrStoreNotFound, storeID)
	}
	ep := resolvedPool.Primary

	// Prefer an active poolGeneration referenced by hintSlots matching storeID or resolved primary.
	for _, slot := range hintSlots {
		g := slot.active.Load()
		if g != nil && (g.poolSpec.PoolID == storeID || g.endpoint.ID == ep.ID) && endpointEqual(g.endpoint, ep) && g.acquire() {
			return g.backend, g.release, nil
		}
	}

	// Next check coordinator's deduplicated active pool map by pool/store ID or physical primary ID.
	m.coord.mu.RLock()
	activeGen := m.coord.activeByStore[storeID]
	if activeGen == nil && ep.ID != storeID {
		activeGen = m.coord.activeByStore[ep.ID]
	}
	m.coord.mu.RUnlock()
	if activeGen != nil && endpointEqual(activeGen.endpoint, ep) && activeGen.acquire() {
		return activeGen.backend, activeGen.release, nil
	}

	// Otherwise open a temporary backend handle for the resolved primary endpoint via the registered driver plugin.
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

func (m *DataMigrator) finishCutover(
	ctx context.Context,
	plan migrationPlan,
	source, target datastoreport.Backend,
	status *storageport.MigrationStatus,
	releaseTarget func(),
	onFreeze func(context.Context, storageport.WriteFreeze) (func(context.Context), error),
	cutover func(context.Context) error,
) error {
	stage := func(name string) {
		status.State = name
		status.UpdatedAt = m.coord.now().UnixMilli()
		m.saveStatus(*status)
	}
	stage("freezing")
	srcPrimaryID := status.SourceStoreID
	if rp, ok := m.coord.router.Snapshot().ResolvePool(status.SourceStoreID); ok && rp.Primary.ID != "" {
		srcPrimaryID = rp.Primary.ID
	}

	// A physical relay can claim through any proxy on the source endpoint.
	// Drain all of those writers while copying shared partitions.
	frozen := make([]*scopeSlot, 0, len(plan.slots))
	defer func() {
		for i := len(frozen) - 1; i >= 0; i-- {
			frozen[i].unfreezeWrites()
		}
	}()
	slots := plan.slots
	var sharedOwners []string
	if slices.ContainsFunc(plan.collections, func(mc migrationCollection) bool { return mc.spec.OwnerField != "" }) {
		m.coord.mu.RLock()
		slots = nil
		for _, key := range slices.Sorted(maps.Keys(m.coord.slots)) {
			slot := m.coord.slots[key]
			if g := slot.active.Load(); g != nil && (g.endpoint.ID == srcPrimaryID || g.poolSpec.PoolID == status.SourceStoreID) {
				slots = append(slots, slot)
				sharedOwners = append(sharedOwners, slot.owner)
			}
		}
		m.coord.mu.RUnlock()
	}
	for _, slot := range slots {
		if err := slot.freezeWrites(ctx); err != nil {
			return fmt.Errorf("freeze writes for %s: %w", slot.owner, err)
		}
		frozen = append(frozen, slot)
	}
	if onFreeze != nil {
		unfreezeCluster, err := onFreeze(ctx, storageport.WriteFreeze{
			ScopeKind:     status.ScopeKind,
			Target:        status.Target,
			SourceStoreID: srcPrimaryID,
			SharedOwners:  sharedOwners,
		})
		if err != nil {
			return fmt.Errorf("publish cross-process write freeze: %w", err)
		}
		if unfreezeCluster != nil {
			defer unfreezeCluster(context.Background())
		}
	}
	for _, slot := range plan.slots {
		if g := slot.active.Load(); g == nil || g.backend != source {
			return storageport.ErrMigrationConflict
		}
	}
	stage("verifying")
	verifyCutoff := m.coord.now().UTC()
	var verified migrationDigest
	for _, mc := range plan.collections {
		want, err := mc.digest(ctx, source, m.batchSize, verifyCutoff)
		if err != nil {
			return fmt.Errorf("verify source %q: %w", mc.spec.Name, err)
		}
		got, err := mc.digest(ctx, target, m.batchSize, verifyCutoff)
		if err != nil {
			return fmt.Errorf("verify target %q: %w", mc.spec.Name, err)
		}
		// A stable collection needs no second write, key lookup or delete.
		if !want.equal(got) {
			var deltaDocs int64
			if err := mc.scan(ctx, source, m.batchSize, func(batch []datastoreport.RawDoc) error {
				deltaDocs += int64(len(batch))
				return mc.upsert(ctx, target, batch)
			}); err != nil {
				return fmt.Errorf("delta sync %q: %w", mc.spec.Name, err)
			}
			status.IncrementalCaughtUp += deltaDocs
			if err := mc.prune(ctx, source, target, m.batchSize); err != nil {
				return fmt.Errorf("prune %q: %w", mc.spec.Name, err)
			}
			got, err = mc.digest(ctx, target, m.batchSize, verifyCutoff)
			if err != nil {
				return fmt.Errorf("verify after delta %q: %w", mc.spec.Name, err)
			}
			if !want.equal(got) {
				status.ShadowMismatches++
				return fmt.Errorf("migration verification mismatch for %q: source (%d, %s), target (%d, %s)", mc.spec.Name, want.count, want.checksum(), got.count, got.checksum())
			}
		}
		if status.ShadowVerify {
			// Sample read-compare up to 16 documents directly via Collection.FindOne to prove driver query parity.
			sampled := 0
			sampleErr := mc.scan(ctx, source, 16, func(batch []datastoreport.RawDoc) error {
				for _, doc := range batch {
					if sampled >= 16 {
						break
					}
					sampled++
					var targetDoc datastoreport.Document
					if fErr := target.Collection(mc.owner, mc.spec.Name).FindOne(ctx, datastoreport.Eq("_id", doc.ID), datastoreport.FindOneOptions{ReadPrimary: true}, &targetDoc); fErr != nil {
						status.ShadowMismatches++
						return fmt.Errorf("shadow verify read %q/_id=%s: %w", mc.spec.Name, doc.ID, fErr)
					}
				}
				return nil
			})
			if sampleErr != nil {
				return sampleErr
			}
		}
		verified.count += want.count
		verified.sum.Add(&verified.sum, &want.sum)
	}
	if err := plan.recoverSequences(ctx, m.coord, source, target); err != nil {
		return err
	}
	status.VerifiedChecksum = verified.checksum()
	status.CopiedDocuments = verified.count
	releaseTarget()
	stage("cutting_over")
	if cutover == nil {
		return fmt.Errorf("%w: missing cutover", storageport.ErrInvalidStorageState)
	}
	if err := cutover(ctx); err != nil {
		return fmt.Errorf("migration cutover failed: %w", err)
	}
	latestTop := m.coord.router.Snapshot()
	wantPrimaryID := status.TargetStoreID
	if rp, ok := latestTop.ResolvePool(status.TargetStoreID); ok && rp.Primary.ID != "" {
		wantPrimaryID = rp.Primary.ID
	}
	for _, slot := range plan.slots {
		g := slot.active.Load()
		if g == nil || (g.endpoint.ID != wantPrimaryID && g.poolSpec.PoolID != status.TargetStoreID) {
			return fmt.Errorf("migration cutover did not activate %q for %s", status.TargetStoreID, slot.owner)
		}
	}
	return nil
}

func (mc migrationCollection) filter() datastoreport.Filter {
	if mc.spec.OwnerField == "" {
		return datastoreport.All()
	}
	return datastoreport.In(mc.spec.OwnerField, mc.owners)
}

func (mc migrationCollection) scan(ctx context.Context, b datastoreport.Backend, size int, fn func([]datastoreport.RawDoc) error) error {
	return b.ScanCollection(ctx, mc.spec.Name, size, func(batch []datastoreport.RawDoc) error {
		if mc.spec.OwnerField != "" {
			selected := make([]datastoreport.RawDoc, 0, len(batch))
			for _, doc := range batch {
				owner, _ := doc.Doc[mc.spec.OwnerField].(string)
				if slices.Contains(mc.owners, owner) {
					selected = append(selected, doc)
				}
			}
			batch = selected
		}
		if len(batch) == 0 {
			return nil
		}
		return fn(batch)
	})
}

func (mc migrationCollection) upsert(ctx context.Context, b datastoreport.Backend, batch []datastoreport.RawDoc) error {
	if field := mc.spec.OwnerField; field != "" {
		ids := make([]string, len(batch))
		owners := map[string]any{}
		for i, d := range batch {
			ids[i] = d.ID
			owners[d.ID] = d.Doc[field]
		}
		var prior []datastoreport.Document
		if err := b.Collection(mc.owner, mc.spec.Name).Find(ctx, datastoreport.In("_id", ids), datastoreport.FindOptions{Projection: []string{"_id", field}}, &prior); err != nil {
			return err
		}
		for _, doc := range prior {
			if doc[field] != owners[fmt.Sprint(doc["_id"])] {
				return fmt.Errorf("%w: shared collection %s owner collision", storageport.ErrMigrationConflict, mc.spec.Name)
			}
		}
	}
	return b.UpsertRawBatch(ctx, mc.spec.Name, batch)
}

// prune checks a bounded page of target IDs against the frozen source.
func (mc migrationCollection) prune(ctx context.Context, source, target datastoreport.Backend, size int) error {
	return mc.scan(ctx, target, size, func(batch []datastoreport.RawDoc) error {
		ids := make([]string, len(batch))
		for i, d := range batch {
			ids[i] = d.ID
		}
		var matches []datastoreport.Document
		q := datastoreport.And(mc.filter(), datastoreport.In("_id", ids))
		if err := source.Collection(mc.owner, mc.spec.Name).Find(ctx, q, datastoreport.FindOptions{Projection: []string{"_id"}}, &matches); err != nil {
			return err
		}
		alive := map[string]bool{}
		for _, d := range matches {
			alive[fmt.Sprint(d["_id"])] = true
		}
		ids = slices.DeleteFunc(ids, func(id string) bool { return alive[id] })
		if len(ids) == 0 {
			return nil
		}
		_, err := target.Collection(mc.owner, mc.spec.Name).DeleteMany(ctx, datastoreport.And(mc.filter(), datastoreport.In("_id", ids)))
		return err
	})
}

// Driver scan order differs. Sum length-delimited record hashes to compare
// multisets without retaining all document bodies or identifiers.
type migrationDigest struct {
	sum   big.Int
	count int64
}

func (mc migrationCollection) digest(ctx context.Context, b datastoreport.Backend, size int, cutoff time.Time) (*migrationDigest, error) {
	d := new(migrationDigest)
	err := mc.scan(ctx, b, size, func(batch []datastoreport.RawDoc) error { return d.add(mc.spec, cutoff, batch) })
	return d, err
}

func (d *migrationDigest) equal(other *migrationDigest) bool {
	return d.count == other.count && d.sum.Cmp(&other.sum) == 0
}

func (d *migrationDigest) add(spec datastoreport.CollectionSpec, cutoff time.Time, batch []datastoreport.RawDoc) error {
	ttlFields := collectionTTLFields(spec)
	for _, item := range batch {
		if !cutoff.IsZero() && item.ExpiresAt != nil && !item.ExpiresAt.After(cutoff) {
			continue
		}
		docForHash := item.Doc
		if len(ttlFields) > 0 && item.Doc != nil {
			docForHash = normalizeDocTTLFieldsToMillis(item.Doc, ttlFields)
		}
		body, err := datastoreport.MarshalCanonicalJSON(docForHash)
		if err != nil {
			return err
		}
		expiry := ""
		if item.ExpiresAt != nil {
			expiry = item.ExpiresAt.UTC().Truncate(time.Millisecond).Format(time.RFC3339Nano)
		}
		h := sha512.New()
		if _, err := fmt.Fprintf(h, "%q %q %q ", spec.Name, item.ID, expiry); err != nil {
			return err
		}
		if _, err := h.Write(body); err != nil {
			return err
		}
		d.sum.Add(&d.sum, new(big.Int).SetBytes(h.Sum(nil)))
		d.count++
	}
	return nil
}

func collectionTTLFields(spec datastoreport.CollectionSpec) []string {
	var fields []string
	if f := strings.TrimSpace(spec.RetentionAt); f != "" {
		fields = append(fields, f)
	}
	for _, idx := range spec.Indexes {
		if idx.ExpireAfter > 0 && len(idx.Keys) == 1 {
			if f := strings.TrimSpace(idx.Keys[0].Field); f != "" && !slices.Contains(fields, f) {
				fields = append(fields, f)
			}
		}
	}
	return fields
}

func normalizeDocTTLFieldsToMillis(doc datastoreport.Document, fields []string) datastoreport.Document {
	cp := datastoreport.CloneDoc(doc)
	for _, path := range fields {
		parts := strings.Split(path, ".")
		cur := map[string]any(cp)
		for i := 0; i < len(parts)-1; i++ {
			next, ok := cur[parts[i]]
			if !ok {
				cur = nil
				break
			}
			switch m := next.(type) {
			case map[string]any:
				cur = m
			case datastoreport.Document:
				cur = map[string]any(m)
			default:
				cur = nil
			}
			if cur == nil {
				break
			}
		}
		if cur == nil {
			continue
		}
		leaf := parts[len(parts)-1]
		val, exists := cur[leaf]
		if !exists {
			continue
		}
		switch t := val.(type) {
		case time.Time:
			cur[leaf] = t.UTC().Truncate(time.Millisecond)
		case *time.Time:
			if t != nil {
				tr := t.UTC().Truncate(time.Millisecond)
				cur[leaf] = tr
			}
		case string:
			if parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(t)); err == nil && !parsed.IsZero() {
				cur[leaf] = parsed.UTC().Truncate(time.Millisecond).Format(time.RFC3339Nano)
			}
		}
	}
	return cp
}

func (d *migrationDigest) checksum() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d:%x", d.count, d.sum.Bytes()))
	return hex.EncodeToString(sum[:])
}
