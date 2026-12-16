package topology

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const redactedSentinel = "********"

// ProberCollection gathers engine connectivity probers contributed to slot "storage.probers@1".
type ProberCollection struct {
	mu       sync.RWMutex
	byID     map[string]storageport.EndpointProber
	byDriver map[string]storageport.EndpointProber
}

// NewProberCollection constructs an empty ProberCollection.
func NewProberCollection() *ProberCollection {
	return &ProberCollection{
		byID:     map[string]storageport.EndpointProber{},
		byDriver: map[string]storageport.EndpointProber{},
	}
}

// ProberID returns the stable contribution identity of p.
func (c *ProberCollection) ProberID(p storageport.EndpointProber) string {
	return strings.TrimSpace(p.ID)
}

// AddProber registers one driver EndpointProber by ID and normalized driver aliases.
func (c *ProberCollection) AddProber(p storageport.EndpointProber) error {
	id := strings.TrimSpace(p.ID)
	if id == "" || p.Probe == nil {
		return fmt.Errorf("storage endpoint prober %q requires ID and Probe function", p.ID)
	}
	if len(p.Drivers) == 0 {
		return fmt.Errorf("storage endpoint prober %q must declare at least one driver", id)
	}

	keys := make([]string, 0, len(p.Drivers))
	seenLocal := map[string]bool{}
	for _, raw := range p.Drivers {
		lower := strings.ToLower(strings.TrimSpace(raw))
		if lower == "" {
			return fmt.Errorf("storage endpoint prober %q contains empty driver name", id)
		}
		if !seenLocal[lower] {
			seenLocal[lower] = true
			keys = append(keys, lower)
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.byID[id]; exists {
		return fmt.Errorf("duplicate storage endpoint prober ID %q", id)
	}
	for _, key := range keys {
		if existing, exists := c.byDriver[key]; exists {
			return fmt.Errorf("storage endpoint prober driver %q already registered by %q", key, existing.ID)
		}
	}

	cp := p
	cp.ID = id
	cp.Drivers = slices.Clone(p.Drivers)
	c.byID[id] = cp
	for _, key := range keys {
		c.byDriver[key] = cp
	}
	return nil
}

// Lookup returns the registered EndpointProber matching driverName.
func (c *ProberCollection) Lookup(driverName string) (storageport.EndpointProber, bool) {
	if c == nil {
		return storageport.EndpointProber{}, false
	}
	raw := strings.ToLower(strings.TrimSpace(driverName))
	if raw == "" {
		return storageport.EndpointProber{}, false
	}
	canonical := normalizeDriverKey(raw)

	c.mu.RLock()
	defer c.mu.RUnlock()
	if p, ok := c.byDriver[canonical]; ok {
		return p, true
	}
	p, ok := c.byDriver[raw]
	return p, ok
}

// SlotReporterCollection gathers live slot status reporters contributed to slot "storage.slot-reporters@1".
type SlotReporterCollection struct {
	mu        sync.RWMutex
	byID      map[string]storageport.SlotStatusReporter
	reporters []storageport.SlotStatusReporter
}

// NewSlotReporterCollection constructs an empty SlotReporterCollection.
func NewSlotReporterCollection() *SlotReporterCollection {
	return &SlotReporterCollection{
		byID: map[string]storageport.SlotStatusReporter{},
	}
}

// ReporterID returns the stable contribution identity of r.
func (c *SlotReporterCollection) ReporterID(r storageport.SlotStatusReporter) string {
	return strings.TrimSpace(r.ID)
}

// AddSlotReporter registers one live slot status reporter.
func (c *SlotReporterCollection) AddSlotReporter(r storageport.SlotStatusReporter) error {
	id := strings.TrimSpace(r.ID)
	if id == "" || r.Report == nil {
		return fmt.Errorf("storage slot reporter %q requires ID and Report function", r.ID)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.byID[id]; exists {
		return fmt.Errorf("duplicate storage slot reporter ID %q", id)
	}
	r.ID = id
	c.byID[id] = r
	c.reporters = append(c.reporters, r)
	return nil
}

// Snapshot returns all registered reporters sorted deterministically by ID.
func (c *SlotReporterCollection) Snapshot() []storageport.SlotStatusReporter {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	out := slices.Clone(c.reporters)
	c.mu.RUnlock()
	slices.SortFunc(out, func(a, b storageport.SlotStatusReporter) int {
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// ManagerOptions configures Manager construction.
type ManagerOptions struct {
	Router                storageport.Router
	Mutator               RouterMutator
	Admin                 runtimecfg.AdminStore
	Migrator              storageport.MigrationExecutor
	DataGovernance        storageport.DataStoreGovernance
	Objects               objectstore.Store
	BlobMigrators         *BlobMigratorCollection
	Clock                 clock.Source
	Logger                *slog.Logger
	Probers               *ProberCollection
	SlotReporters         *SlotReporterCollection
	SchedulerInterval     time.Duration
	FreezePropagationWait *time.Duration
}

// Manager implements storage.GovernanceManager for dynamic Console storage orchestration,
// live endpoint probing, StoragePools, remote control-store migration, keyring rotation,
// panoramic backups, stateless_ha live migrations, sanitized clones, and High-Sec Data Explorer.
type Manager struct {
	router                storageport.Router
	mutator               RouterMutator
	admin                 runtimecfg.AdminStore
	migrator              storageport.MigrationExecutor
	dsGov                 storageport.DataStoreGovernance
	objects               objectstore.Store
	blobMigrators         *BlobMigratorCollection
	clock                 clock.Source
	logger                *slog.Logger
	probers               *ProberCollection
	slotReporters         *SlotReporterCollection
	schedulerInterval     time.Duration
	freezePropagationWait *time.Duration

	opMu           sync.Mutex
	backupGCMu     sync.RWMutex
	govMu          sync.RWMutex
	manualCordons  map[string]bool
	cloneHistory   []storageport.CloneStatus
	blobMigrations []storageport.MigrationStatus
}

var _ storageport.GovernanceManager = (*Manager)(nil)

// NewManager constructs a Manager without performing I/O.
func NewManager(opts ManagerOptions) (*Manager, error) {
	if opts.Router == nil || opts.Mutator == nil || opts.Admin == nil {
		return nil, errors.New("system.storage.manager requires router, mutator, and runtimecfg admin store")
	}
	probers := opts.Probers
	if probers == nil {
		probers = NewProberCollection()
	}
	reporters := opts.SlotReporters
	if reporters == nil {
		reporters = NewSlotReporterCollection()
	}
	return &Manager{
		router:            opts.Router,
		mutator:           opts.Mutator,
		admin:             opts.Admin,
		migrator:          opts.Migrator,
		dsGov:             opts.DataGovernance,
		objects:           opts.Objects,
		blobMigrators:     opts.BlobMigrators,
		clock:             opts.Clock,
		logger:            opts.Logger,
		probers:               probers,
		slotReporters:         reporters,
		schedulerInterval:     opts.SchedulerInterval,
		freezePropagationWait: opts.FreezePropagationWait,
		manualCordons:         map[string]bool{},
	}, nil
}

func (m *Manager) ClusterMode() storageport.ClusterMode {
	return m.router.ClusterMode()
}

func (m *Manager) Snapshot() storageport.Topology {
	return m.router.Snapshot()
}

func (m *Manager) Subscribe(fn func(storageport.Topology)) func() {
	return m.router.Subscribe(fn)
}

func (m *Manager) ResolveRole(role string) (storageport.Endpoint, bool) {
	return m.router.ResolveRole(role)
}

func (m *Manager) ResolveExtension(manifestID, group string, supported ...storageport.EngineKind) (storageport.Endpoint, error) {
	return m.router.ResolveExtension(manifestID, group, supported...)
}

func (m *Manager) StoresByKind(kind storageport.EngineKind) []storageport.Endpoint {
	return m.router.StoresByKind(kind)
}

// SlotStatuses aggregates runtime active generation and draining states from all reporters.
func (m *Manager) SlotStatuses() []storageport.SlotStatus {
	reporters := m.slotReporters.Snapshot()
	var statuses []storageport.SlotStatus
	for _, r := range reporters {
		if items := r.Report(); len(items) > 0 {
			statuses = append(statuses, items...)
		}
	}
	slices.SortFunc(statuses, func(a, b storageport.SlotStatus) int {
		return cmp.Or(
			strings.Compare(a.Slot, b.Slot),
			strings.Compare(a.Scope, b.Scope),
			strings.Compare(a.StoreID, b.StoreID),
		)
	})
	return statuses
}

// RedactedView returns the credential-safe topology snapshot enriched with live SlotStatuses.
func (m *Manager) RedactedView() storageport.TopologyView {
	for {
		view := m.router.RedactedView()
		view.Slots = m.SlotStatuses()
		view.NodeHealth = m.NodeHealthStatuses()
		if m.router.Snapshot().Version != view.Version {
			continue
		}
		for i := range view.Slots {
			if view.Slots[i].LastSwapError != "" {
				// Driver errors may include connection strings and credentials.
				view.Slots[i].LastSwapError = "storage pool update failed"
			}
		}
		return view
	}
}

// ProbeEndpoint dispatches live connectivity testing to the matching driver EndpointProber.
func (m *Manager) ProbeEndpoint(ctx context.Context, ep storageport.Endpoint) storageport.ProbeResult {
	if ctx == nil {
		ctx = context.Background()
	}
	candidate := ep.Clone()
	candidate.ID = strings.TrimSpace(candidate.ID)
	candidate.Driver = strings.TrimSpace(candidate.Driver)
	candidate.URI = strings.TrimSpace(candidate.URI)
	candidate.Path = strings.TrimSpace(candidate.Path)
	candidate.Database = strings.TrimSpace(candidate.Database)
	candidate.Username = strings.TrimSpace(candidate.Username)
	candidate.Timeout = strings.TrimSpace(candidate.Timeout)

	if kind, loc, canonical, ok := ClassifyDriver(candidate.Driver); ok {
		candidate.Driver = canonical
		if candidate.Kind == "" {
			candidate.Kind = kind
		}
		if candidate.Locality == "" {
			candidate.Locality = loc
		}
	}

	if candidate.ID != "" {
		cur := m.router.Snapshot()
		if existing, ok := cur.Stores[candidate.ID]; ok &&
			normalizeDriverKey(existing.Driver) == normalizeDriverKey(candidate.Driver) {
			candidate = mergePreservedSecrets(candidate, existing)
		}
	}

	if candidate.Driver == "" {
		return storageport.ProbeResult{
			StoreID:   candidate.ID,
			Kind:      candidate.Kind,
			Reachable: false,
			Error:     "storage endpoint driver is required",
		}
	}
	prober, ok := m.probers.Lookup(candidate.Driver)
	if !ok {
		return storageport.ProbeResult{
			StoreID:   candidate.ID,
			Driver:    candidate.Driver,
			Kind:      candidate.Kind,
			Reachable: false,
			Error:     fmt.Sprintf("no endpoint prober registered for driver %q", candidate.Driver),
		}
	}

	started := clock.Now(m.clock)
	res := prober.Probe(ctx, candidate)
	if res.StoreID == "" {
		res.StoreID = candidate.ID
	}
	if res.Driver == "" {
		res.Driver = candidate.Driver
	}
	if res.Kind == "" {
		res.Kind = candidate.Kind
	}
	if res.LatencyMs < 0 {
		res.LatencyMs = clock.Now(m.clock).Sub(started).Milliseconds()
	}
	return res
}

// UpsertEndpoint validates, merges preserved secret fields on updates, persists encrypted
// topology state into ConfigStore with optimistic locking, and applies it to DynamicRouter.
func (m *Manager) UpsertEndpoint(ctx context.Context, ep storageport.Endpoint, expectedVersion *int64, actor, note string) (storageport.TopologyView, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.TopologyView{}, err
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()

	normalized, err := normalizeEndpoint(ep)
	if err != nil {
		return storageport.TopologyView{}, err
	}

	cur := m.router.Snapshot()
	if m.isBootstrapConfigStore(cur, normalized.ID) {
		return storageport.TopologyView{}, fmt.Errorf("%w: cannot modify tier-0 config store %q", storageport.ErrBootstrapStoreLock, normalized.ID)
	}
	if cur.ClusterMode == storageport.ClusterStatelessHA && normalized.Locality == storageport.LocalityEmbeddedLocal {
		return storageport.TopologyView{}, fmt.Errorf("%w: embedded_local store %q is forbidden in stateless_ha mode", storageport.ErrClusterLocalStore, normalized.ID)
	}

	if existing, exists := cur.Stores[normalized.ID]; exists {
		normalized = mergePreservedSecrets(normalized, existing)
	}

	next := cur.Clone()
	if next.Stores == nil {
		next.Stores = map[string]storageport.Endpoint{}
	}
	next.Stores[normalized.ID] = normalized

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

// DeleteEndpoint removes an unreferenced dynamic endpoint after rejecting Tier-0 or active bindings.
func (m *Manager) DeleteEndpoint(ctx context.Context, storeID string, expectedVersion *int64, actor, note string) (storageport.TopologyView, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.TopologyView{}, err
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()

	id := strings.TrimSpace(storeID)
	if id == "" {
		return storageport.TopologyView{}, fmt.Errorf("%w: store ID is required", storageport.ErrInvalidStorageState)
	}

	cur := m.router.Snapshot()
	if m.isBootstrapConfigStore(cur, id) {
		return storageport.TopologyView{}, fmt.Errorf("%w: cannot delete tier-0 config store %q", storageport.ErrBootstrapStoreLock, id)
	}
	if _, exists := cur.Stores[id]; !exists {
		return storageport.TopologyView{}, fmt.Errorf("%w: store %q", storageport.ErrStoreNotFound, id)
	}

	refs := cur.ReferencedStoreIDs()
	if usedBy := refs[id]; len(usedBy) > 0 {
		return storageport.TopologyView{}, fmt.Errorf("%w: store %q is referenced by %s", storageport.ErrStoreInUse, id, strings.Join(usedBy, ", "))
	}

	next := cur.Clone()
	delete(next.Stores, id)
	next.CordonedStores = normalizeCordonedStores(next.CordonedStores, next.Stores)
	if err := next.Validate(); err != nil {
		return storageport.TopologyView{}, err
	}

	if err := m.persistAndApplyLocked(ctx, next, expectedVersion, actor, note); err != nil {
		return storageport.TopologyView{}, err
	}
	return m.RedactedView(), nil
}

// UpdateBindings validates logical-to-physical store assignments, enforces stateless_ha
// anti-split-brain rules and non-empty DataStore migration safety, then persists and applies.
func (m *Manager) UpdateBindings(ctx context.Context, bindings storageport.Bindings, forceNonEmpty bool, expectedVersion *int64, actor, note string) (storageport.TopologyView, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.TopologyView{}, err
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()

	cur := m.router.Snapshot()
	normalized := normalizeBindings(bindings)
	bootConfigID := m.bootstrapConfigID(cur)
	if normalized.Config == "" {
		normalized.Config = bootConfigID
	} else if bootConfigID != "" && normalized.Config != bootConfigID {
		return storageport.TopologyView{}, fmt.Errorf("%w: config binding %q cannot replace tier-0 store %q",
			storageport.ErrBootstrapStoreLock, normalized.Config, bootConfigID)
	}

	next := cur.Clone()
	next.Bindings = normalized

	if err := next.Validate(); err != nil {
		return storageport.TopologyView{}, err
	}
	if err := validateBindingKinds(next); err != nil {
		return storageport.TopologyView{}, err
	}

	if !forceNonEmpty && m.migrator != nil {
		changed := changedDataStoreScopes(cur, next)
		for _, ch := range changed {
			hasData, err := m.migrator.HasPersistedData(ctx, ch.scopeKind, ch.target)
			if err != nil {
				return storageport.TopologyView{}, err
			}
			if hasData {
				return storageport.TopologyView{}, fmt.Errorf("%w: %s %q contains persisted data; run live migration or set forceNonEmpty",
					storageport.ErrMigrationRequired, ch.scopeKind, ch.target)
			}
		}
	}
	if !forceNonEmpty {
		if bm, ok := m.blobMigrators.Primary(); ok && bm.HasObjects != nil {
			oldBlobID := effectiveRoleStoreID(cur, storageport.RoleBlob)
			newBlobID := effectiveRoleStoreID(next, storageport.RoleBlob)
			if oldBlobID != "" && oldBlobID != newBlobID {
				if oldPool, ok := cur.ResolveRolePool(storageport.RoleBlob); ok {
					hasObjs, err := bm.HasObjects(ctx, oldPool.Primary)
					if err != nil {
						return storageport.TopologyView{}, err
					}
					if hasObjs {
						return storageport.TopologyView{}, fmt.Errorf("%w: role %q contains persisted objects; run live migration or set forceNonEmpty",
							storageport.ErrMigrationRequired, storageport.RoleBlob)
					}
				}
			}
		}
	}

	if err := m.persistAndApplyLocked(ctx, next, expectedVersion, actor, note); err != nil {
		return storageport.TopologyView{}, err
	}
	return m.RedactedView(), nil
}

// StartMigration validates source and target store compatibility and executes a controlled
// live migration with atomic ConfigStore & DynamicRouter cutover.
func (m *Manager) StartMigration(ctx context.Context, req storageport.MigrationRequest, actor string) (storageport.MigrationStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.MigrationStatus{}, err
	}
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

	scopeKind := strings.ToLower(strings.TrimSpace(req.ScopeKind))
	target := strings.TrimSpace(req.Target)
	targetStoreID := strings.TrimSpace(req.TargetStoreID)
	if target == "" {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: migration target is required", storageport.ErrInvalidStorageState)
	}
	if targetStoreID == "" {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: targetStoreId is required", storageport.ErrInvalidStorageState)
	}
	if (scopeKind == "role" && target == storageport.RoleBlob) || scopeKind == "domain_blob" || scopeKind == "domainblob" {
		return m.executeBlobMigrationLocked(ctx, req, scopeKind, target, targetStoreID, actor)
	}
	if m.migrator == nil {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: datastore migrator is unavailable", storageport.ErrInvalidStorageState)
	}
	switch scopeKind {
	case "extension", "group":
	case "role":
		if target == storageport.RoleConfig {
			return storageport.MigrationStatus{}, fmt.Errorf("%w: tier-0 config store cannot be migrated at runtime", storageport.ErrBootstrapStoreLock)
		}
		if target != storageport.RoleDefault && target != storageport.RoleJobs && target != storageport.RoleAudit {
			return storageport.MigrationStatus{}, fmt.Errorf("%w: role %q is not a datastore migration target", storageport.ErrEngineIncompatible, target)
		}
	default:
		return storageport.MigrationStatus{}, fmt.Errorf("%w: unsupported migration scopeKind %q", storageport.ErrInvalidStorageState, req.ScopeKind)
	}

	cur := m.router.Snapshot()
	targetPool, ok := cur.ResolvePool(targetStoreID)
	if !ok {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: target store %q", storageport.ErrStoreNotFound, targetStoreID)
	}
	targetEP := targetPool.Primary
	if !storageport.IsDataStoreKind(targetEP.Kind) {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: target store %q has non-datastore kind %s", storageport.ErrEngineIncompatible, targetStoreID, targetEP.Kind)
	}
	sourceStoreID, sourcePool, err := m.resolveMigrationSourceStore(cur, scopeKind, target)
	if err != nil {
		return storageport.MigrationStatus{}, err
	}
	if sourceStoreID == targetStoreID || sourcePool.Primary.ID == targetEP.ID {
		return storageport.MigrationStatus{}, fmt.Errorf("%w: source and target store %q must differ", storageport.ErrInvalidStorageState, sourceStoreID)
	}

	normalizedReq := storageport.MigrationRequest{
		ScopeKind:           scopeKind,
		Target:              target,
		TargetStoreID:       targetStoreID,
		CopyOnly:            req.CopyOnly,
		ShadowVerify:        req.ShadowVerify,
		IncludeBlobs:        req.IncludeBlobs,
		ThrottleBytesPerSec: req.ThrottleBytesPerSec,
	}

	if m.router.ClusterMode() == storageport.ClusterStatelessHA {
		fenceID, releaseFence, fenceErr := m.acquireClusterMigrationFence(ctx, scopeKind+":"+target, actor)
		if fenceErr != nil {
			return storageport.MigrationStatus{}, fenceErr
		}
		defer releaseFence()
		normalizedReq.ClusterFenceID = fenceID
	}
	if !normalizedReq.CopyOnly {
		normalizedReq.OnFreeze = m.makeClusterWriteFreezeHook(actor)
	}

	onCutover := func(cutCtx context.Context) error {
		latest := m.router.Snapshot()
		if !topologiesEqual(cur, latest) {
			return runtimecfg.ErrVersionConflict
		}
		resolvedTarget, exists := latest.ResolvePool(targetStoreID)
		if !exists {
			return fmt.Errorf("%w: target store %q disappeared before cutover", storageport.ErrStoreNotFound, targetStoreID)
		}
		ep := resolvedTarget.Primary
		if !storageport.IsDataStoreKind(ep.Kind) {
			return fmt.Errorf("%w: target store %q has incompatible kind %s", storageport.ErrEngineIncompatible, targetStoreID, ep.Kind)
		}

		next := latest.Clone()
		switch scopeKind {
		case "role":
			switch target {
			case storageport.RoleDefault:
				next.Bindings.Default = targetStoreID
			case storageport.RoleJobs:
				next.Bindings.Jobs = targetStoreID
			case storageport.RoleAudit:
				next.Bindings.Audit = targetStoreID
			}
		case "group":
			if next.Bindings.Groups == nil {
				next.Bindings.Groups = map[string]string{}
			}
			next.Bindings.Groups[target] = targetStoreID
		case "extension":
			if next.Bindings.Extensions == nil {
				next.Bindings.Extensions = map[string]string{}
			}
			next.Bindings.Extensions[target] = targetStoreID
		}

		if err := next.Validate(); err != nil {
			return err
		}
		if err := validateBindingKinds(next); err != nil {
			return err
		}

		note := fmt.Sprintf("migration cutover %s:%s -> %s", scopeKind, target, targetStoreID)
		return m.persistAndApplyLocked(cutCtx, next, &latest.Version, actor, note)
	}

	return m.migrator.ExecuteMigration(ctx, normalizedReq, sourceStoreID, strings.TrimSpace(actor), onCutover)
}

// GetMigration looks up one migration status by ID across blob and datastore migrators.
func (m *Manager) GetMigration(ctx context.Context, id string) (storageport.MigrationStatus, bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return storageport.MigrationStatus{}, false, err
	}
	m.govMu.RLock()
	for _, item := range m.blobMigrations {
		if item.ID == id {
			m.govMu.RUnlock()
			return item, true, nil
		}
	}
	m.govMu.RUnlock()
	if m.migrator == nil {
		return storageport.MigrationStatus{}, false, nil
	}
	return m.migrator.GetMigration(ctx, id)
}

// ListMigrations returns recent migration statuses merged across blob and datastore migrators.
func (m *Manager) ListMigrations(ctx context.Context, limit int) ([]storageport.MigrationStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var dsItems []storageport.MigrationStatus
	if m.migrator != nil {
		var err error
		dsItems, err = m.migrator.ListMigrations(ctx, limit)
		if err != nil {
			return nil, err
		}
	}
	m.govMu.RLock()
	blobItems := slices.Clone(m.blobMigrations)
	m.govMu.RUnlock()
	if len(blobItems) == 0 {
		return dsItems, nil
	}
	merged := make([]storageport.MigrationStatus, 0, len(dsItems)+len(blobItems))
	merged = append(merged, blobItems...)
	merged = append(merged, dsItems...)
	slices.SortFunc(merged, func(a, b storageport.MigrationStatus) int {
		return cmp.Or(cmp.Compare(b.StartedAt, a.StartedAt), strings.Compare(b.ID, a.ID))
	})
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	return merged, nil
}

func (m *Manager) bootstrapConfigID(cur storageport.Topology) string {
	if id := strings.TrimSpace(m.mutator.BootstrapConfigStoreID()); id != "" {
		return id
	}
	return strings.TrimSpace(cur.Bindings.Config)
}

func (m *Manager) isBootstrapConfigStore(cur storageport.Topology, storeID string) bool {
	bootID := m.bootstrapConfigID(cur)
	return bootID != "" && storeID == bootID
}

func (m *Manager) persistAndApplyLocked(ctx context.Context, next storageport.Topology, expectedVersion *int64, actor, note string) error {
	values, err := encodeTopologyValues(next)
	if err != nil {
		return err
	}
	base := next.Version
	if expectedVersion != nil && *expectedVersion != base {
		return runtimecfg.ErrVersionConflict
	}
	next.Version++
	return m.mutator.PersistAndApply(ctx, next, func() (bool, error) {
		rec, err := m.admin.PutNamespace(ctx, Namespace, values, runtimecfg.PutNamespaceOptions{
			ExpectedVersion: &base, ActorAccountID: strings.TrimSpace(actor), ChangeNote: strings.TrimSpace(note),
		})
		if rec.Version == next.Version && rec.Namespace == Namespace {
			return true, err
		}
		if err == nil {
			err = runtimecfg.ErrVersionConflict
		}
		return false, err
	})
}

func (m *Manager) resolveMigrationSourceStore(cur storageport.Topology, scopeKind, target string) (string, storageport.ResolvedPool, error) {
	var id string
	switch scopeKind {
	case "role":
		switch target {
		case storageport.RoleDefault:
			id = cur.Bindings.Default
		case storageport.RoleJobs:
			id = cur.Bindings.Jobs
			if id == "" {
				id = cur.Bindings.Default
			}
		case storageport.RoleAudit:
			id = cur.Bindings.Audit
			if id == "" {
				id = cur.Bindings.Default
			}
		}
		if id == "" {
			return "", storageport.ResolvedPool{}, fmt.Errorf("%w: role %q", storageport.ErrSlotUnbound, target)
		}
	case "group":
		id = cur.Bindings.Groups[target]
		if id == "" {
			id = cur.Bindings.Default
		}
	case "extension":
		id = cur.Bindings.Extensions[target]
		if id == "" {
			for _, st := range m.SlotStatuses() {
				if st.Scope == target && st.StoreID != "" {
					id = st.StoreID
					break
				}
			}
		}
		if id == "" {
			id = cur.Bindings.Default
		}
	}
	if id == "" {
		return "", storageport.ResolvedPool{}, fmt.Errorf("%w: %s %q", storageport.ErrSlotUnbound, scopeKind, target)
	}
	resolved, ok := cur.ResolvePool(id)
	if !ok {
		return "", storageport.ResolvedPool{}, fmt.Errorf("%w: source store %q", storageport.ErrStoreNotFound, id)
	}
	if !storageport.IsDataStoreKind(resolved.Primary.Kind) {
		return "", storageport.ResolvedPool{}, fmt.Errorf("%w: source store %q has non-datastore kind %s", storageport.ErrEngineIncompatible, id, resolved.Primary.Kind)
	}
	return id, resolved, nil
}

func normalizeDriverKey(raw string) string {
	if _, _, canonical, ok := ClassifyDriver(raw); ok {
		return canonical
	}
	return strings.ToLower(strings.TrimSpace(raw))
}

func normalizeEndpoint(ep storageport.Endpoint) (storageport.Endpoint, error) {
	out := ep.Clone()
	out.ID = strings.TrimSpace(out.ID)
	out.Driver = strings.TrimSpace(out.Driver)
	out.URI = strings.TrimSpace(out.URI)
	out.Path = strings.TrimSpace(out.Path)
	out.Database = strings.TrimSpace(out.Database)
	out.Username = strings.TrimSpace(out.Username)
	out.TLSCA = strings.TrimSpace(out.TLSCA)
	out.TLSCert = strings.TrimSpace(out.TLSCert)
	out.TLSKey = strings.TrimSpace(out.TLSKey)
	out.Timeout = strings.TrimSpace(out.Timeout)

	if out.ID == "" {
		return storageport.Endpoint{}, fmt.Errorf("%w: store ID is required", storageport.ErrInvalidStorageState)
	}
	if out.Driver == "" {
		return storageport.Endpoint{}, fmt.Errorf("%w: store %q requires driver", storageport.ErrInvalidStorageState, out.ID)
	}
	if kind, loc, canonical, ok := ClassifyDriver(out.Driver); ok {
		out.Driver = canonical
		if out.Kind == "" {
			out.Kind = kind
		} else if out.Kind != kind {
			return storageport.Endpoint{}, fmt.Errorf("%w: driver %q requires kind %s, got %s",
				storageport.ErrInvalidStorageState, canonical, kind, out.Kind)
		}
		if out.Locality == "" {
			out.Locality = loc
		} else if out.Locality != loc {
			return storageport.Endpoint{}, fmt.Errorf("%w: driver %q requires locality %s, got %s",
				storageport.ErrInvalidStorageState, canonical, loc, out.Locality)
		}
	}
	return out, nil
}

func isSensitiveOptionKey(k string) bool {
	return storageport.IsSensitiveStorageOptionKey(k)
}

func mergePreservedSecrets(incoming, existing storageport.Endpoint) storageport.Endpoint {
	out := incoming.Clone()
	if out.Password == "" || out.Password == redactedSentinel {
		out.Password = existing.Password
	}
	if out.TLSKey == "" || out.TLSKey == redactedSentinel {
		out.TLSKey = existing.TLSKey
	}
	if len(existing.Options) > 0 {
		for k, oldVal := range existing.Options {
			if !isSensitiveOptionKey(k) || oldVal == "" {
				continue
			}
			if out.Options == nil {
				out.Options = map[string]string{}
			}
			curVal, present := out.Options[k]
			if !present || curVal == "" || curVal == redactedSentinel {
				out.Options[k] = oldVal
			}
		}
	}
	return out
}

func normalizeBindingMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		tk := strings.TrimSpace(k)
		tv := strings.TrimSpace(v)
		if tk == "" || tv == "" {
			continue
		}
		out[tk] = tv
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeBindings(b storageport.Bindings) storageport.Bindings {
	return storageport.Bindings{
		Config:       strings.TrimSpace(b.Config),
		Audit:        strings.TrimSpace(b.Audit),
		Jobs:         strings.TrimSpace(b.Jobs),
		Blob:         strings.TrimSpace(b.Blob),
		Cache:        strings.TrimSpace(b.Cache),
		RateLimit:    strings.TrimSpace(b.RateLimit),
		PubSub:       strings.TrimSpace(b.PubSub),
		Search:       strings.TrimSpace(b.Search),
		Default:      strings.TrimSpace(b.Default),
		Groups:       normalizeBindingMap(b.Groups),
		Extensions:   normalizeBindingMap(b.Extensions),
		DomainBlobs:  normalizeBindingMap(b.DomainBlobs),
		DomainSearch: normalizeBindingMap(b.DomainSearch),
	}
}

func validateBindingKinds(top storageport.Topology) error {
	checkDataStore := func(slot, storeID string) error {
		if storeID == "" {
			return nil
		}
		resolved, ok := top.ResolvePool(storeID)
		if !ok {
			return fmt.Errorf("%w: slot %q references unknown store or pool %q", storageport.ErrStoreNotFound, slot, storeID)
		}
		ep := resolved.Primary
		if !storageport.IsDataStoreKind(ep.Kind) {
			return fmt.Errorf("%w: slot %q requires relational or document store, got %q (kind=%s)",
				storageport.ErrEngineIncompatible, slot, ep.ID, ep.Kind)
		}
		return nil
	}
	checkKind := func(slot, storeID string, want storageport.EngineKind) error {
		if storeID == "" {
			return nil
		}
		resolved, ok := top.ResolvePool(storeID)
		if !ok {
			return fmt.Errorf("%w: slot %q references unknown store or pool %q", storageport.ErrStoreNotFound, slot, storeID)
		}
		ep := resolved.Primary
		if ep.Kind != want {
			return fmt.Errorf("%w: slot %q requires %s store, got %q (kind=%s)",
				storageport.ErrEngineIncompatible, slot, want, ep.ID, ep.Kind)
		}
		return nil
	}

	for _, pair := range [][2]string{
		{storageport.RoleConfig, top.Bindings.Config},
		{storageport.RoleDefault, top.Bindings.Default},
		{storageport.RoleJobs, top.Bindings.Jobs},
		{storageport.RoleAudit, top.Bindings.Audit},
	} {
		if err := checkDataStore(pair[0], pair[1]); err != nil {
			return err
		}
	}
	if err := checkKind(storageport.RoleBlob, top.Bindings.Blob, storageport.KindBlob); err != nil {
		return err
	}
	if err := checkKind(storageport.RoleCache, top.Bindings.Cache, storageport.KindEphemeral); err != nil {
		return err
	}
	if err := checkKind(storageport.RoleRateLimit, top.Bindings.RateLimit, storageport.KindEphemeral); err != nil {
		return err
	}
	if err := checkKind(storageport.RolePubSub, top.Bindings.PubSub, storageport.KindEphemeral); err != nil {
		return err
	}
	if err := checkKind(storageport.RoleSearch, top.Bindings.Search, storageport.KindSearch); err != nil {
		return err
	}
	for _, group := range slices.Sorted(maps.Keys(top.Bindings.Groups)) {
		if err := checkDataStore("groups."+group, top.Bindings.Groups[group]); err != nil {
			return err
		}
	}
	for _, ext := range slices.Sorted(maps.Keys(top.Bindings.Extensions)) {
		if err := checkDataStore("extensions."+ext, top.Bindings.Extensions[ext]); err != nil {
			return err
		}
	}
	for _, ext := range slices.Sorted(maps.Keys(top.Bindings.DomainBlobs)) {
		if err := checkKind("domainBlobs."+ext, top.Bindings.DomainBlobs[ext], storageport.KindBlob); err != nil {
			return err
		}
	}
	for _, ext := range slices.Sorted(maps.Keys(top.Bindings.DomainSearch)) {
		if err := checkKind("domainSearch."+ext, top.Bindings.DomainSearch[ext], storageport.KindSearch); err != nil {
			return err
		}
	}
	return nil
}

type scopeChange struct {
	scopeKind string
	target    string
}

func effectiveRoleStoreID(top storageport.Topology, role string) string {
	ep, ok := top.ResolveRole(role)
	if !ok {
		return ""
	}
	return ep.ID
}

func effectiveGroupStoreID(top storageport.Topology, group string) string {
	if id := top.Bindings.Groups[group]; id != "" {
		return id
	}
	return top.Bindings.Default
}

func changedDataStoreScopes(cur, next storageport.Topology) []scopeChange {
	var changes []scopeChange
	for _, role := range []string{storageport.RoleDefault, storageport.RoleJobs, storageport.RoleAudit} {
		oldID := effectiveRoleStoreID(cur, role)
		newID := effectiveRoleStoreID(next, role)
		if oldID != "" && oldID != newID {
			changes = append(changes, scopeChange{scopeKind: "role", target: role})
		}
	}

	groupSet := map[string]bool{}
	for g := range cur.Bindings.Groups {
		groupSet[g] = true
	}
	for g := range next.Bindings.Groups {
		groupSet[g] = true
	}
	for _, g := range slices.Sorted(maps.Keys(groupSet)) {
		oldID := effectiveGroupStoreID(cur, g)
		newID := effectiveGroupStoreID(next, g)
		if oldID != "" && oldID != newID {
			changes = append(changes, scopeChange{scopeKind: "group", target: g})
		}
	}

	extSet := map[string]bool{}
	for e := range cur.Bindings.Extensions {
		extSet[e] = true
	}
	for e := range next.Bindings.Extensions {
		extSet[e] = true
	}
	for _, ext := range slices.Sorted(maps.Keys(extSet)) {
		oldExplicit := cur.Bindings.Extensions[ext]
		newExplicit := next.Bindings.Extensions[ext]
		if oldExplicit == newExplicit {
			continue
		}
		// Skip only when pinning/unpinning to the exact same default store with no group overrides.
		if oldExplicit == "" && newExplicit == cur.Bindings.Default && len(cur.Bindings.Groups) == 0 {
			continue
		}
		if newExplicit == "" && oldExplicit == next.Bindings.Default && len(next.Bindings.Groups) == 0 {
			continue
		}
		changes = append(changes, scopeChange{scopeKind: "extension", target: ext})
	}
	return changes
}
