// Package storage defines vendor-neutral multi-store topology contracts,
// logical-to-physical slot routing, engine capability classification,
// dynamic Console orchestration, online endpoint probing, live cross-engine
// migration statuses, and aggregated readiness probes.
package storage

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
)

// EngineKind classifies a storage backend by its data model and access pattern.
type EngineKind string

const (
	KindRelational EngineKind = "relational"
	KindDocument   EngineKind = "document"
	KindBlob       EngineKind = "blob"
	KindEphemeral  EngineKind = "ephemeral"
	KindSearch     EngineKind = "search"
)

// IsDataStoreKind reports whether k can host engine-agnostic structured domain data
// (SQLite, PostgreSQL, or MongoDB via contracts/infra/datastore).
func IsDataStoreKind(k EngineKind) bool {
	return k == KindRelational || k == KindDocument
}

// Locality distinguishes single-node embedded files/memory from network-shared cluster stores.
type Locality string

const (
	LocalityEmbeddedLocal Locality = "embedded_local"
	LocalityNetworkShared Locality = "network_shared"
)

// ClusterMode declares whether the process operates as a single node or a stateless multi-replica cluster.
type ClusterMode string

const (
	ClusterSingleNode  ClusterMode = "single_node"
	ClusterStatelessHA ClusterMode = "stateless_ha"
)

// Logical infrastructure storage roles.
const (
	RoleConfig    = "config"
	RoleAudit     = "audit"
	RoleJobs      = "jobs"
	RoleBlob      = "blob"
	RoleCache     = "cache"
	RoleRateLimit = "ratelimit"
	RolePubSub    = "pubsub"
	RoleSearch    = "search"
	RoleDefault   = "default"
)

var (
	ErrStoreNotFound          = errors.New("storage endpoint not found")
	ErrSlotUnbound            = errors.New("storage slot is not bound")
	ErrEngineIncompatible     = errors.New("bound storage engine kind is incompatible with consumer")
	ErrClusterLocalStore      = errors.New("stateless_ha cluster mode forbids embedded_local store for shared role")
	ErrInvalidStorageState    = errors.New("invalid storage topology configuration")
	ErrStoreInUse             = errors.New("storage endpoint is still referenced by active bindings")
	ErrBootstrapStoreLock     = errors.New("tier-0 bootstrap config store cannot be deleted or replaced from runtime console")
	ErrMigrationClusterUnsafe = errors.New("online migration requires a single writer process")
	ErrMigrationRequired      = errors.New("target binding change requires controlled migration for non-empty source store")
	ErrMigrationConflict      = errors.New("another migration is already active for the same target scope")
	ErrMigrationNotFound      = errors.New("storage migration task not found")
)

// Endpoint describes one named physical store instance managed dynamically via ConfigStore
// (or seeded from Tier 0 bootstrap).
type Endpoint struct {
	ID          string            `json:"id"`
	Driver      string            `json:"driver"`
	Kind        EngineKind        `json:"kind"`
	Locality    Locality          `json:"locality"`
	URI         string            `json:"uri,omitempty"`
	Path        string            `json:"path,omitempty"`
	Database    string            `json:"database,omitempty"`
	Username    string            `json:"username,omitempty"`
	Password    string            `json:"password,omitempty"`
	TLSCA       string            `json:"tlsCa,omitempty"`
	TLSCert     string            `json:"tlsCert,omitempty"`
	TLSKey      string            `json:"tlsKey,omitempty"`
	MaxPoolSize uint64            `json:"maxPoolSize,omitempty"`
	Timeout     string            `json:"timeout,omitempty"`
	Options     map[string]string `json:"options,omitempty"`
}

// Clone returns an isolated deep copy of e.
func (e Endpoint) Clone() Endpoint {
	out := e
	if e.Options != nil {
		out.Options = maps.Clone(e.Options)
	}
	return out
}

// Bindings maps logical roles, domain groups, and extension manifests to physical store IDs or virtual pool IDs.
type Bindings struct {
	Config       string            `json:"config"`
	Audit        string            `json:"audit,omitempty"`
	Jobs         string            `json:"jobs,omitempty"`
	Blob         string            `json:"blob,omitempty"`
	Cache        string            `json:"cache,omitempty"`
	RateLimit    string            `json:"ratelimit,omitempty"`
	PubSub       string            `json:"pubsub,omitempty"`
	Search       string            `json:"search,omitempty"`
	Default      string            `json:"default,omitempty"`
	Groups       map[string]string `json:"groups,omitempty"`
	Extensions   map[string]string `json:"extensions,omitempty"`
	DomainBlobs  map[string]string `json:"domainBlobs,omitempty"`
	DomainSearch map[string]string `json:"domainSearch,omitempty"`
}

// Clone returns an isolated deep copy of b.
func (b Bindings) Clone() Bindings {
	out := b
	if b.Groups != nil {
		out.Groups = maps.Clone(b.Groups)
	}
	if b.Extensions != nil {
		out.Extensions = maps.Clone(b.Extensions)
	}
	if b.DomainBlobs != nil {
		out.DomainBlobs = maps.Clone(b.DomainBlobs)
	}
	if b.DomainSearch != nil {
		out.DomainSearch = maps.Clone(b.DomainSearch)
	}
	return out
}

// Topology is the validated multi-store and virtual-pool graph shared across engine hosts and synced across replicas.
type Topology struct {
	Version        int64                  `json:"version,omitempty"`
	ClusterMode    ClusterMode            `json:"clusterMode"`
	Stores         map[string]Endpoint    `json:"stores"`
	Pools          map[string]StoragePool `json:"pools,omitempty"`
	CordonedStores []string               `json:"cordonedStores,omitempty"`
	Bindings       Bindings               `json:"bindings"`
}

// IsCordoned reports whether storeID is marked manually cordoned in t.
func (t Topology) IsCordoned(storeID string) bool {
	trimmed := strings.TrimSpace(storeID)
	if trimmed == "" || len(t.CordonedStores) == 0 {
		return false
	}
	return slices.Contains(t.CordonedStores, trimmed)
}

// Clone returns a deep isolated copy of t.
func (t Topology) Clone() Topology {
	cp := Topology{
		Version:     t.Version,
		ClusterMode: t.ClusterMode,
		Stores:      make(map[string]Endpoint, len(t.Stores)),
		Bindings:    t.Bindings.Clone(),
	}
	for id, ep := range t.Stores {
		cp.Stores[id] = ep.Clone()
	}
	if len(t.Pools) > 0 {
		cp.Pools = make(map[string]StoragePool, len(t.Pools))
		for id, p := range t.Pools {
			cp.Pools[id] = p.Clone()
		}
	}
	if len(t.CordonedStores) > 0 {
		cp.CordonedStores = slices.Clone(t.CordonedStores)
	}
	return cp
}

// Validate checks internal referential integrity and stateless HA cluster split-brain invariants.
func (t Topology) Validate() error {
	mode := t.ClusterMode
	if mode == "" {
		mode = ClusterSingleNode
	}
	if mode != ClusterSingleNode && mode != ClusterStatelessHA {
		return fmt.Errorf("%w: unsupported cluster mode %q", ErrInvalidStorageState, mode)
	}
	for id, ep := range t.Stores {
		if strings.TrimSpace(id) == "" || id != ep.ID {
			return fmt.Errorf("%w: store key %q mismatches endpoint ID %q", ErrInvalidStorageState, id, ep.ID)
		}
		if strings.TrimSpace(ep.Driver) == "" || ep.Kind == "" {
			return fmt.Errorf("%w: store %q requires driver and engine kind", ErrInvalidStorageState, id)
		}
		if ep.Locality != LocalityEmbeddedLocal && ep.Locality != LocalityNetworkShared {
			return fmt.Errorf("%w: store %q has invalid locality %q", ErrInvalidStorageState, id, ep.Locality)
		}
	}
	for pid, pool := range t.Pools {
		if strings.TrimSpace(pid) == "" || pid != pool.ID {
			return fmt.Errorf("%w: pool key %q mismatches pool ID %q", ErrInvalidStorageState, pid, pool.ID)
		}
		if err := pool.Validate(t.Stores, mode); err != nil {
			return err
		}
	}
	checkRef := func(slot, storeID string) error {
		if storeID == "" {
			return nil
		}
		if pool, isPool := t.Pools[storeID]; isPool {
			return pool.Validate(t.Stores, mode)
		}
		ep, ok := t.Stores[storeID]
		if !ok {
			return fmt.Errorf("%w: slot %q references unknown store %q", ErrStoreNotFound, slot, storeID)
		}
		if mode == ClusterStatelessHA && ep.Locality == LocalityEmbeddedLocal {
			return fmt.Errorf("%w: slot %q bound to embedded local store %q (%s)", ErrClusterLocalStore, slot, ep.ID, ep.Driver)
		}
		return nil
	}
	for _, pair := range [][2]string{
		{RoleConfig, t.Bindings.Config},
		{RoleAudit, t.Bindings.Audit},
		{RoleJobs, t.Bindings.Jobs},
		{RoleBlob, t.Bindings.Blob},
		{RoleCache, t.Bindings.Cache},
		{RoleRateLimit, t.Bindings.RateLimit},
		{RolePubSub, t.Bindings.PubSub},
		{RoleSearch, t.Bindings.Search},
		{RoleDefault, t.Bindings.Default},
	} {
		if err := checkRef(pair[0], pair[1]); err != nil {
			return err
		}
	}
	for _, group := range slices.Sorted(maps.Keys(t.Bindings.Groups)) {
		if err := checkRef("groups."+group, t.Bindings.Groups[group]); err != nil {
			return err
		}
	}
	for _, ext := range slices.Sorted(maps.Keys(t.Bindings.Extensions)) {
		if err := checkRef("extensions."+ext, t.Bindings.Extensions[ext]); err != nil {
			return err
		}
	}
	for _, ext := range slices.Sorted(maps.Keys(t.Bindings.DomainBlobs)) {
		if err := checkRef("domainBlobs."+ext, t.Bindings.DomainBlobs[ext]); err != nil {
			return err
		}
	}
	for _, ext := range slices.Sorted(maps.Keys(t.Bindings.DomainSearch)) {
		if err := checkRef("domainSearch."+ext, t.Bindings.DomainSearch[ext]); err != nil {
			return err
		}
	}
	return nil
}

// ReferencedStoreIDs returns all store IDs currently referenced by any role, group, or extension binding.
func (t Topology) ReferencedStoreIDs() map[string][]string {
	refs := map[string][]string{}
	add := func(slot, id string) {
		if id == "" {
			return
		}
		if pool, isPool := t.Pools[id]; isPool {
			for _, member := range pool.MemberStoreIDs() {
				refs[member] = append(refs[member], slot+"(pool:"+id+")")
			}
			return
		}
		refs[id] = append(refs[id], slot)
	}
	add(RoleConfig, t.Bindings.Config)
	add(RoleAudit, t.Bindings.Audit)
	add(RoleJobs, t.Bindings.Jobs)
	add(RoleBlob, t.Bindings.Blob)
	add(RoleCache, t.Bindings.Cache)
	add(RoleRateLimit, t.Bindings.RateLimit)
	add(RolePubSub, t.Bindings.PubSub)
	add(RoleSearch, t.Bindings.Search)
	add(RoleDefault, t.Bindings.Default)
	for _, g := range slices.Sorted(maps.Keys(t.Bindings.Groups)) {
		add("groups."+g, t.Bindings.Groups[g])
	}
	for _, e := range slices.Sorted(maps.Keys(t.Bindings.Extensions)) {
		add("extensions."+e, t.Bindings.Extensions[e])
	}
	for _, e := range slices.Sorted(maps.Keys(t.Bindings.DomainBlobs)) {
		add("domainBlobs."+e, t.Bindings.DomainBlobs[e])
	}
	for _, e := range slices.Sorted(maps.Keys(t.Bindings.DomainSearch)) {
		add("domainSearch."+e, t.Bindings.DomainSearch[e])
	}
	return refs
}

// ResolveRole resolves a logical infrastructure role (config, audit, jobs, blob, cache, ratelimit, pubsub, search, default).
func (t Topology) ResolveRole(role string) (Endpoint, bool) {
	var id string
	switch role {
	case RoleConfig:
		id = t.Bindings.Config
	case RoleAudit:
		id = t.Bindings.Audit
		if id == "" {
			id = t.Bindings.Default
		}
	case RoleJobs:
		id = t.Bindings.Jobs
		if id == "" {
			id = t.Bindings.Default
		}
	case RoleBlob:
		id = t.Bindings.Blob
	case RoleCache:
		id = t.Bindings.Cache
	case RoleRateLimit:
		id = t.Bindings.RateLimit
		if id == "" {
			id = t.Bindings.Cache
		}
	case RolePubSub:
		id = t.Bindings.PubSub
	case RoleSearch:
		id = t.Bindings.Search
	case RoleDefault:
		id = t.Bindings.Default
	default:
		return Endpoint{}, false
	}
	return t.resolveStoreOrPoolPrimary(id)
}

// ResolveExtension resolves an extension's bound physical endpoint using hierarchical fallback:
// extensions[manifestID] -> groups[group] -> default.
// When supported is non-empty, the resolved endpoint's EngineKind must match one of the supported kinds.
func (t Topology) ResolveExtension(manifestID, group string, supported ...EngineKind) (Endpoint, error) {
	id := ""
	if manifestID != "" {
		id = t.Bindings.Extensions[manifestID]
	}
	if id == "" && group != "" {
		id = t.Bindings.Groups[group]
	}
	if id == "" {
		id = t.Bindings.Default
	}
	if id == "" {
		return Endpoint{}, fmt.Errorf("%w: extension %q (group %q)", ErrSlotUnbound, manifestID, group)
	}
	ep, ok := t.resolveStoreOrPoolPrimary(id)
	if !ok {
		return Endpoint{}, fmt.Errorf("%w: extension %q references store %q", ErrStoreNotFound, manifestID, id)
	}
	if len(supported) > 0 && !slices.Contains(supported, ep.Kind) {
		return Endpoint{}, fmt.Errorf("%w: extension %q bound to store %q (kind=%s, driver=%s), supported=%v",
			ErrEngineIncompatible, manifestID, ep.ID, ep.Kind, ep.Driver, supported)
	}
	return ep.Clone(), nil
}

// StoresByKind returns all configured endpoints matching kind, sorted deterministically by store ID.
func (t Topology) StoresByKind(kind EngineKind) []Endpoint {
	var out []Endpoint
	for _, id := range slices.Sorted(maps.Keys(t.Stores)) {
		ep := t.Stores[id]
		if ep.Kind == kind {
			out = append(out, ep.Clone())
		}
	}
	return out
}

// StoreSummary is the credential-redacted store entry returned to admin consoles.
type StoreSummary struct {
	ID          string            `json:"id"`
	Driver      string            `json:"driver"`
	Kind        EngineKind        `json:"kind"`
	Locality    Locality          `json:"locality"`
	Database    string            `json:"database,omitempty"`
	Username    string            `json:"username,omitempty"`
	Target      string            `json:"target,omitempty"`
	MaxPoolSize uint64            `json:"maxPoolSize,omitempty"`
	Timeout     string            `json:"timeout,omitempty"`
	HasSecret   bool              `json:"hasSecret,omitempty"`
	HasTLS      bool              `json:"hasTls,omitempty"`
	HasTLSKey   bool              `json:"hasTlsKey,omitempty"`
	Options     map[string]string `json:"options,omitempty"`
	UsedBy      []string          `json:"usedBy,omitempty"`
}

// SlotStatus reports runtime active generation and draining state for a dynamically managed slot.
type SlotStatus struct {
	Slot                string `json:"slot"`
	Scope               string `json:"scope,omitempty"`
	StoreID             string `json:"storeId"`
	Driver              string `json:"driver"`
	ActiveGeneration    uint64 `json:"activeGeneration"`
	DrainingGenerations int    `json:"drainingGenerations"`
	LastSwapError       string `json:"lastSwapError,omitempty"`
	LastSwapAt          int64  `json:"lastSwapAt,omitempty"`
}

// TopologyView is the credential-safe snapshot exposed by topology introspection APIs.
type TopologyView struct {
	Version     int64            `json:"version"`
	ClusterMode ClusterMode      `json:"clusterMode"`
	Stores      []StoreSummary   `json:"stores"`
	Pools       []StoragePool    `json:"pools,omitempty"`
	NodeHealth  []NodeHealthView `json:"nodeHealth,omitempty"`
	Bindings    Bindings         `json:"bindings"`
	Slots       []SlotStatus     `json:"slots,omitempty"`
}

// RedactedView builds a deterministic, credential-free summary of t.
func (t Topology) RedactedView() TopologyView {
	mode := t.ClusterMode
	if mode == "" {
		mode = ClusterSingleNode
	}
	refs := t.ReferencedStoreIDs()
	summaries := make([]StoreSummary, 0, len(t.Stores))
	for _, id := range slices.Sorted(maps.Keys(t.Stores)) {
		ep := t.Stores[id]
		safeOpts := redactOptions(ep.Options)
		summaries = append(summaries, StoreSummary{
			ID:          ep.ID,
			Driver:      ep.Driver,
			Kind:        ep.Kind,
			Locality:    ep.Locality,
			Database:    ep.Database,
			Username:    ep.Username,
			Target:      redactTarget(ep),
			MaxPoolSize: ep.MaxPoolSize,
			Timeout:     ep.Timeout,
			HasSecret:   ep.Password != "" || ep.TLSKey != "" || hasSecretOption(ep.Options),
			HasTLS:      ep.TLSCA != "" || ep.TLSCert != "" || ep.TLSKey != "",
			HasTLSKey:   ep.TLSKey != "",
			Options:     safeOpts,
			UsedBy:      refs[id],
		})
	}
	var pools []StoragePool
	if len(t.Pools) > 0 {
		pools = make([]StoragePool, 0, len(t.Pools))
		for _, pid := range slices.Sorted(maps.Keys(t.Pools)) {
			pools = append(pools, t.Pools[pid].Clone())
		}
	}
	return TopologyView{
		Version:     t.Version,
		ClusterMode: mode,
		Stores:      summaries,
		Pools:       pools,
		Bindings:    t.Bindings.Clone(),
	}
}

func hasSecretOption(opts map[string]string) bool {
	for k, v := range opts {
		if v == "" {
			continue
		}
		if IsSensitiveStorageOptionKey(k) {
			return true
		}
	}
	return false
}

func redactOptions(opts map[string]string) map[string]string {
	if len(opts) == 0 {
		return nil
	}
	out := make(map[string]string, len(opts))
	for k, v := range opts {
		if v != "" && IsSensitiveStorageOptionKey(k) {
			out[k] = "********"
		} else {
			out[k] = v
		}
	}
	return out
}

func redactTarget(ep Endpoint) string {
	if ep.Path != "" {
		return ep.Path
	}
	if ep.URI == "" {
		return ""
	}
	u, err := url.Parse(ep.URI)
	if err != nil {
		return "<redacted>"
	}
	u.User = nil
	u.RawQuery = ""
	return u.String()
}

// ProbeResult captures live 5-stage connectivity, latency, and human-readable diagnostic hints for a candidate endpoint.
type ProbeResult struct {
	StoreID          string            `json:"storeId,omitempty"`
	Driver           string            `json:"driver"`
	Kind             EngineKind        `json:"kind"`
	Reachable        bool              `json:"reachable"`
	LatencyMs        int64             `json:"latencyMs"`
	Stage            string            `json:"stage,omitempty"`
	HintCode         string            `json:"hintCode,omitempty"`
	Hint             string            `json:"hint,omitempty"`
	Error            string            `json:"error,omitempty"`
	Details          map[string]string `json:"details,omitempty"`
	EffectiveOptions map[string]string `json:"effectiveOptions,omitempty"`
}

// EndpointProber is contributed by engine drivers to passive slot "storage.probers@1"
// so system.storage can test live connectivity without importing any vendor SDK.
type EndpointProber struct {
	ID      string
	Drivers []string
	Probe   func(ctx context.Context, ep Endpoint) ProbeResult
}

// ProberSink collects engine connectivity probers during assembly.
type ProberSink interface {
	AddProber(EndpointProber) error
}

// SlotStatusReporter is contributed by dynamic hosts (datastore, objectstorage, cachestore, pubsub, search)
// to passive slot "storage.slot-reporters@1".
type SlotStatusReporter struct {
	ID     string
	Report func() []SlotStatus
}

// SlotReporterSink collects live slot status reporters during assembly.
type SlotReporterSink interface {
	AddSlotReporter(SlotStatusReporter) error
}

// MigrationRequest specifies a controlled online cross-engine or cross-instance data migration.
type MigrationRequest struct {
	ScopeKind           string                                                                     `json:"scopeKind"` // "extension" | "group" | "role"
	Target              string                                                                     `json:"target"`    // e.g. "domains.accounts", "community", "jobs", "audit", "default", "blob"
	TargetStoreID       string                                                                     `json:"targetStoreId"`
	CopyOnly            bool                                                                       `json:"copyOnly,omitempty"`
	ShadowVerify        bool                                                                       `json:"shadowVerify,omitempty"`
	IncludeBlobs        bool                                                                       `json:"includeBlobs,omitempty"`
	ThrottleBytesPerSec int64                                                                      `json:"throttleBytesPerSec,omitempty"`
	ClusterFenceID      string                                                                     `json:"-"`
	OnFreeze            func(ctx context.Context, freeze WriteFreeze) (func(context.Context), error) `json:"-"`
}

// MigrationStatus tracks the deterministic state machine of one cross-engine live migration.
type MigrationStatus struct {
	ID                   string `json:"id"`
	ScopeKind            string `json:"scopeKind"`
	Target               string `json:"target"`
	SourceStoreID        string `json:"sourceStoreId"`
	TargetStoreID        string `json:"targetStoreId"`
	CopyOnly             bool   `json:"copyOnly,omitempty"`
	ShadowVerify         bool   `json:"shadowVerify,omitempty"`
	IncludeBlobs         bool   `json:"includeBlobs,omitempty"`
	State                string `json:"state"` // pending | preparing | copying | catching_up | freezing | verifying | cutting_over | completed | paused | rolled_back | canceled | failed
	TotalCollections     int    `json:"totalCollections"`
	CompletedCollections int    `json:"completedCollections"`
	CopiedDocuments      int64  `json:"copiedDocuments"`
	IncrementalCaughtUp  int64  `json:"incrementalCaughtUp,omitempty"`
	ShadowMismatches     int64  `json:"shadowMismatches,omitempty"`
	BlobCopiedObjects    int64  `json:"blobCopiedObjects,omitempty"`
	BlobCopiedBytes      int64  `json:"blobCopiedBytes,omitempty"`
	ThrottleBytesPerSec  int64  `json:"throttleBytesPerSec,omitempty"`
	CanRollback          bool   `json:"canRollback,omitempty"`
	RollbackDeadline     int64  `json:"rollbackDeadline,omitempty"`
	VerifiedChecksum     string `json:"verifiedChecksum,omitempty"`
	Error                string `json:"error,omitempty"`
	ActorAccountID       string `json:"actorAccountId,omitempty"`
	StartedAt            int64  `json:"startedAt"`
	UpdatedAt            int64  `json:"updatedAt"`
	CompletedAt          int64  `json:"completedAt,omitempty"`
}

// MigrationExecutor is provided by system.datastore to execute live cross-engine migrations.
type MigrationExecutor interface {
	HasPersistedData(ctx context.Context, scopeKind, target string) (bool, error)
	ExecuteMigration(ctx context.Context, req MigrationRequest, sourceStoreID, actor string, onCutover func(ctx context.Context) error) (MigrationStatus, error)
	GetMigration(ctx context.Context, id string) (MigrationStatus, bool, error)
	ListMigrations(ctx context.Context, limit int) ([]MigrationStatus, error)
}

// PreparedTopology reserves the resources for one candidate. Commit switches
// admission without I/O. Release runs exactly once after publication or on abort,
// discarding new resources if Commit was never called.
type PreparedTopology struct {
	Commit  func()
	Release func()
}

// PreparingRouter registers a pool host before taking its initial snapshot.
// Preparation must leave current routes usable until all hosts are ready.
type PreparingRouter interface {
	Router
	SubscribePrepare(func(context.Context, Topology) (PreparedTopology, error)) (initial Topology, unsubscribe func(), err error)
}

// Router provides live read and subscription access to the validated storage topology.
type Router interface {
	ClusterMode() ClusterMode
	Snapshot() Topology
	Subscribe(fn func(Topology)) (unsubscribe func())
	ResolveRole(role string) (Endpoint, bool)
	ResolveExtension(manifestID, group string, supported ...EngineKind) (Endpoint, error)
	StoresByKind(kind EngineKind) []Endpoint
	RedactedView() TopologyView
}

// Manager extends Router with full Console dynamic infrastructure orchestration capabilities.
type Manager interface {
	Router
	SlotStatuses() []SlotStatus
	ProbeEndpoint(ctx context.Context, ep Endpoint) ProbeResult
	UpsertEndpoint(ctx context.Context, ep Endpoint, expectedVersion *int64, actor, note string) (TopologyView, error)
	DeleteEndpoint(ctx context.Context, storeID string, expectedVersion *int64, actor, note string) (TopologyView, error)
	UpdateBindings(ctx context.Context, bindings Bindings, forceNonEmpty bool, expectedVersion *int64, actor, note string) (TopologyView, error)
	StartMigration(ctx context.Context, req MigrationRequest, actor string) (MigrationStatus, error)
	GetMigration(ctx context.Context, id string) (MigrationStatus, bool, error)
	ListMigrations(ctx context.Context, limit int) ([]MigrationStatus, error)
}

type staticRouter struct{ top Topology }

// NewRouter returns an immutable Router backed by a deep copy of t.
func NewRouter(t Topology) Router {
	return &staticRouter{top: t.Clone()}
}

func (r *staticRouter) ClusterMode() ClusterMode {
	if r.top.ClusterMode == "" {
		return ClusterSingleNode
	}
	return r.top.ClusterMode
}
func (r *staticRouter) Snapshot() Topology                       { return r.top.Clone() }
func (r *staticRouter) Subscribe(func(Topology)) func()          { return func() {} }
func (r *staticRouter) ResolveRole(role string) (Endpoint, bool) { return r.top.ResolveRole(role) }
func (r *staticRouter) ResolveExtension(manifestID, group string, supported ...EngineKind) (Endpoint, error) {
	return r.top.ResolveExtension(manifestID, group, supported...)
}
func (r *staticRouter) StoresByKind(kind EngineKind) []Endpoint { return r.top.StoresByKind(kind) }
func (r *staticRouter) RedactedView() TopologyView              { return r.top.RedactedView() }

// ReadinessProbe is contributed by active storage engine hosts to slot "storage.probes@1".
type ReadinessProbe struct {
	ID      string
	StoreID string
	Kind    EngineKind
	Check   func(context.Context) error
}

// ProbeSink receives storage engine readiness probes during assembly.
type ProbeSink interface {
	AddProbe(ReadinessProbe) error
}
