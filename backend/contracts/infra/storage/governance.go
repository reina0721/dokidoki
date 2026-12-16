package storage

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// NodeHealthState classifies the autonomous health and routing status of a physical store node.
type NodeHealthState string

const (
	NodeHealthy  NodeHealthState = "healthy"
	NodeDegraded NodeHealthState = "degraded"
	NodeCordoned NodeHealthState = "cordoned"
	NodeWarming  NodeHealthState = "warming"
)

// NodeHealthView summarizes EWMA latency, error rate, disk watermark, and autonomous cordon state.
type NodeHealthView struct {
	StoreID        string          `json:"storeId"`
	Driver         string          `json:"driver"`
	Kind           EngineKind      `json:"kind"`
	State          NodeHealthState `json:"state"`
	EwmaLatencyMs  float64         `json:"ewmaLatencyMs"`
	ErrorRate      float64         `json:"errorRate"`
	TotalCalls     int64           `json:"totalCalls"`
	ManualCordon   bool            `json:"manualCordon,omitempty"`
	DiskUsedPct    float64         `json:"diskUsedPct,omitempty"`
	DiskFreeBytes  int64           `json:"diskFreeBytes,omitempty"`
	LastError      string          `json:"lastError,omitempty"`
	LastCheckedAt  int64           `json:"lastCheckedAt,omitempty"`
}

// StoragePool groups physical endpoints into a self-governing primary/replica or hot/cold virtual pool.
type StoragePool struct {
	ID                  string     `json:"id"`
	Kind                EngineKind `json:"kind"`
	Primary             string     `json:"primary"`
	ReadReplicas        []string   `json:"readReplicas,omitempty"`
	Standbys            []string   `json:"standbys,omitempty"`
	ColdStoreID         string     `json:"coldStoreId,omitempty"`
	FallbackReadStoreID string     `json:"fallbackReadStoreId,omitempty"`
}

// Clone returns an isolated deep copy of p.
func (p StoragePool) Clone() StoragePool {
	out := p
	if p.ReadReplicas != nil {
		out.ReadReplicas = slices.Clone(p.ReadReplicas)
	}
	if p.Standbys != nil {
		out.Standbys = slices.Clone(p.Standbys)
	}
	return out
}

// MemberStoreIDs returns all distinct physical store IDs participating in p.
func (p StoragePool) MemberStoreIDs() []string {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		trimmed := strings.TrimSpace(id)
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			out = append(out, trimmed)
		}
	}
	add(p.Primary)
	for _, r := range p.ReadReplicas {
		add(r)
	}
	for _, s := range p.Standbys {
		add(s)
	}
	add(p.ColdStoreID)
	add(p.FallbackReadStoreID)
	return out
}

// Validate verifies that all referenced stores exist, match compatible EngineKinds, and obey cluster locality.
func (p StoragePool) Validate(stores map[string]Endpoint, mode ClusterMode) error {
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Primary) == "" || p.Kind == "" {
		return fmt.Errorf("%w: storage pool %q requires id, kind, and primary store", ErrInvalidStorageState, p.ID)
	}
	for _, sid := range p.MemberStoreIDs() {
		ep, ok := stores[sid]
		if !ok {
			return fmt.Errorf("%w: pool %q references unknown store %q", ErrStoreNotFound, p.ID, sid)
		}
		if IsDataStoreKind(p.Kind) {
			if !IsDataStoreKind(ep.Kind) {
				return fmt.Errorf("%w: pool %q (kind=%s) cannot contain store %q (kind=%s)", ErrEngineIncompatible, p.ID, p.Kind, sid, ep.Kind)
			}
		} else if ep.Kind != p.Kind {
			return fmt.Errorf("%w: pool %q (kind=%s) cannot contain store %q (kind=%s)", ErrEngineIncompatible, p.ID, p.Kind, sid, ep.Kind)
		}
		if mode == ClusterStatelessHA && ep.Locality == LocalityEmbeddedLocal {
			return fmt.Errorf("%w: pool %q member %q uses embedded_local in stateless_ha mode", ErrClusterLocalStore, p.ID, sid)
		}
	}
	return nil
}

// ResolvedPool carries the concrete Endpoints resolved for a role or extension binding.
type ResolvedPool struct {
	PoolID       string
	Primary      Endpoint
	ReadReplicas []Endpoint
	Standbys     []Endpoint
	ColdStore    *Endpoint
	FallbackRead *Endpoint
}

func (t Topology) resolveStoreOrPoolPrimary(id string) (Endpoint, bool) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return Endpoint{}, false
	}
	if pool, isPool := t.Pools[trimmed]; isPool {
		if !t.IsCordoned(pool.Primary) {
			if ep, ok := t.Stores[pool.Primary]; ok {
				return ep.Clone(), true
			}
		}
		for _, sid := range pool.Standbys {
			if !t.IsCordoned(sid) {
				if ep, ok := t.Stores[sid]; ok {
					return ep.Clone(), true
				}
			}
		}
		ep, ok := t.Stores[pool.Primary]
		if !ok {
			return Endpoint{}, false
		}
		return ep.Clone(), true
	}
	ep, ok := t.Stores[trimmed]
	if !ok {
		return Endpoint{}, false
	}
	return ep.Clone(), true
}

// ResolvePool resolves either a StoragePool or a single-endpoint synthetic pool for a binding target ID.
// When a pool's Primary is cordoned and a healthy non-cordoned Standby exists, ResolvePool automatically
// promotes that Standby as Primary while filtering cordoned ReadReplicas out of active read routing.
func (t Topology) ResolvePool(targetID string) (ResolvedPool, bool) {
	trimmed := strings.TrimSpace(targetID)
	if trimmed == "" {
		return ResolvedPool{}, false
	}
	if pool, isPool := t.Pools[trimmed]; isPool {
		prim, ok := t.Stores[pool.Primary]
		if !ok {
			return ResolvedPool{}, false
		}
		activePrimary := prim.Clone()
		promotedID := ""
		if t.IsCordoned(pool.Primary) {
			for _, sid := range pool.Standbys {
				if !t.IsCordoned(sid) {
					if sb, exists := t.Stores[sid]; exists {
						activePrimary = sb.Clone()
						promotedID = sid
						break
					}
				}
			}
		}
		res := ResolvedPool{
			PoolID:  pool.ID,
			Primary: activePrimary,
		}
		for _, rid := range pool.ReadReplicas {
			if t.IsCordoned(rid) || rid == activePrimary.ID {
				continue
			}
			if ep, exists := t.Stores[rid]; exists {
				res.ReadReplicas = append(res.ReadReplicas, ep.Clone())
			}
		}
		for _, sid := range pool.Standbys {
			if sid == promotedID {
				continue
			}
			if ep, exists := t.Stores[sid]; exists {
				res.Standbys = append(res.Standbys, ep.Clone())
			}
		}
		if pool.ColdStoreID != "" && !t.IsCordoned(pool.ColdStoreID) {
			if ep, exists := t.Stores[pool.ColdStoreID]; exists {
				cp := ep.Clone()
				res.ColdStore = &cp
			}
		}
		if pool.FallbackReadStoreID != "" && !t.IsCordoned(pool.FallbackReadStoreID) {
			if ep, exists := t.Stores[pool.FallbackReadStoreID]; exists {
				cp := ep.Clone()
				res.FallbackRead = &cp
			}
		}
		return res, true
	}
	ep, ok := t.Stores[trimmed]
	if !ok {
		return ResolvedPool{}, false
	}
	return ResolvedPool{
		PoolID:  ep.ID,
		Primary: ep.Clone(),
	}, true
}

// ResolveRolePool returns the full ResolvedPool (primary, replicas, cold/fallback) for a logical role.
func (t Topology) ResolveRolePool(role string) (ResolvedPool, bool) {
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
		return ResolvedPool{}, false
	}
	return t.ResolvePool(id)
}

// ResolveDomainBlobPool resolves a domain-specific blob binding from t.Bindings.DomainBlobs,
// falling back cleanly to the global RoleBlob pool when no domain override is configured.
func (t Topology) ResolveDomainBlobPool(domain string) (ResolvedPool, bool) {
	key := strings.TrimSpace(domain)
	if key != "" && len(t.Bindings.DomainBlobs) > 0 {
		if id := strings.TrimSpace(t.Bindings.DomainBlobs[key]); id != "" {
			if rp, ok := t.ResolvePool(id); ok {
				return rp, true
			}
		}
		if idx := strings.IndexByte(key, '.'); idx > 0 {
			if id := strings.TrimSpace(t.Bindings.DomainBlobs[key[idx+1:]]); id != "" {
				if rp, ok := t.ResolvePool(id); ok {
					return rp, true
				}
			}
		}
	}
	return t.ResolveRolePool(RoleBlob)
}

// ResolveDomainSearch resolves a domain-specific search binding from t.Bindings.DomainSearch,
// falling back cleanly to the global RoleSearch endpoint when no domain override is configured.
func (t Topology) ResolveDomainSearch(domain string) (Endpoint, bool) {
	key := strings.TrimSpace(domain)
	if key != "" && len(t.Bindings.DomainSearch) > 0 {
		if id := strings.TrimSpace(t.Bindings.DomainSearch[key]); id != "" {
			if ep, ok := t.resolveStoreOrPoolPrimary(id); ok {
				return ep, true
			}
		}
		if idx := strings.IndexByte(key, '.'); idx > 0 {
			if id := strings.TrimSpace(t.Bindings.DomainSearch[key[idx+1:]]); id != "" {
				if ep, ok := t.resolveStoreOrPoolPrimary(id); ok {
					return ep, true
				}
			}
		}
	}
	return t.ResolveRole(RoleSearch)
}

// BootstrapBeacon is the local 0600 file (<DATA_DIR>/bootstrap.json) shared across all 11
// backend deliverables so control-plane ConfigStore cutovers persist cleanly across restarts.
type BootstrapBeacon struct {
	Version         int         `json:"version"`
	ClusterMode     ClusterMode `json:"clusterMode,omitempty"`
	ControlEndpoint Endpoint    `json:"controlEndpoint"`
	ActiveKeyID     string      `json:"activeKeyId,omitempty"`
	UpdatedBy       string      `json:"updatedBy,omitempty"`
	UpdatedAt       int64       `json:"updatedAt"`
}

// ControlMigrationRequest migrates the Tier-0 control-plane ConfigStore itself to a remote
// PostgreSQL or MongoDB endpoint (or new local path) and atomically writes bootstrap.json.
type ControlMigrationRequest struct {
	TargetEndpoint Endpoint `json:"targetEndpoint"`
	ChangeNote     string   `json:"changeNote,omitempty"`
}

// ControlMigrationResult reports the outcome of a live ConfigStore migration and beacon writeback.
type ControlMigrationResult struct {
	PreviousStoreID    string `json:"previousStoreId"`
	ActiveStoreID      string `json:"activeStoreId"`
	ActiveDriver       string `json:"activeDriver"`
	ActiveTarget       string `json:"activeTarget"`
	MigratedNamespaces int    `json:"migratedNamespaces"`
	MigratedFlags      int    `json:"migratedFlags"`
	BeaconPath         string `json:"beaconPath"`
	SwitchedAt         int64  `json:"switchedAt"`
}

// KeyringStatus summarizes active and historical envelope encryption keys in controlconfig.
type KeyringStatus struct {
	ActiveKeyID         string   `json:"activeKeyId"`
	LoadedKeyIDs        []string `json:"loadedKeyIds"`
	EncryptedNamespaces int      `json:"encryptedNamespaces"`
	LastRotatedAt       int64    `json:"lastRotatedAt,omitempty"`
}

// KeyRotationResult reports an online zero-downtime master key rotation and credential re-encryption.
type KeyRotationResult struct {
	PreviousKeyID     string `json:"previousKeyId"`
	ActiveKeyID       string `json:"activeKeyId"`
	ReencryptedCount  int    `json:"reencryptedCount"`
	RotatedAt         int64  `json:"rotatedAt"`
}

// MigrationAction enumerates live control commands on an active or completed migration.
type MigrationAction string

const (
	MigrationPause    MigrationAction = "pause"
	MigrationResume   MigrationAction = "resume"
	MigrationCancel   MigrationAction = "cancel"
	MigrationRollback MigrationAction = "rollback"
)

// BackupRequest initiates a panoramic consistency snapshot (control config + datastores + incremental blobs).
type BackupRequest struct {
	Label             string `json:"label,omitempty"`
	IncludeBlobs      bool   `json:"includeBlobs"`
	VerifyRestore     bool   `json:"verifyRestore"`
	TargetBlobStoreID string `json:"targetBlobStoreId,omitempty"`
	Trigger           string `json:"trigger,omitempty"` // "manual" | "scheduled" | "pre_update"
}

// BackupRecord describes one persisted panoramic backup snapshot manifest.
type BackupRecord struct {
	ID                string   `json:"id"`
	Label             string   `json:"label,omitempty"`
	Trigger           string   `json:"trigger"`
	State             string   `json:"state"` // running | verifying | completed | failed
	KeyFingerprint    string   `json:"keyFingerprint,omitempty"`
	IncludedStores    []string `json:"includedStores"`
	TotalCollections  int      `json:"totalCollections"`
	TotalDocuments    int64    `json:"totalDocuments"`
	BlobObjects       int64    `json:"blobObjects"`
	BlobBytes         int64    `json:"blobBytes"`
	ArchiveSizeBytes  int64    `json:"archiveSizeBytes"`
	ArchiveLocation   string   `json:"archiveLocation,omitempty"`
	VerifiedRestore   bool     `json:"verifiedRestore"`
	ChecksumSHA256    string   `json:"checksumSha256,omitempty"`
	Error             string   `json:"error,omitempty"`
	ActorAccountID    string   `json:"actorAccountId,omitempty"`
	CreatedAt         int64    `json:"createdAt"`
	CompletedAt       int64    `json:"completedAt,omitempty"`
}

// BackupPolicy configures automated scheduled backups, target storage, and retention pruning.
type BackupPolicy struct {
	Enabled           bool   `json:"enabled"`
	CronSchedule      string `json:"cronSchedule"`
	IncludeBlobs      bool   `json:"includeBlobs"`
	VerifyAfterBackup bool   `json:"verifyAfterBackup"`
	TargetBlobStoreID string `json:"targetBlobStoreId,omitempty"`
	RetainCount       int    `json:"retainCount"`
	PreUpdateHook     bool   `json:"preUpdateHook"`
}

// CloneMode classifies the granularity of an environment clone.
type CloneMode string

const (
	CloneSkeleton CloneMode = "skeleton" // schemas + sanitized runtime config + roles only
	CloneSliced   CloneMode = "sliced"   // recent window / sampled subset
	CloneFull     CloneMode = "full"     // full dataset mirror
)

// CloneRequest specifies a sanitized environment or tenant clone operation.
type CloneRequest struct {
	Mode                  CloneMode  `json:"mode"`
	SourceBackupID        string     `json:"sourceBackupId,omitempty"` // empty = clone from live stores
	TargetEndpoint        Endpoint   `json:"targetEndpoint"`
	SliceDays             int        `json:"sliceDays,omitempty"`
	SamplePercent         int        `json:"samplePercent,omitempty"`
	SanitizePII           bool       `json:"sanitizePii"`
	QuarantineSideEffects bool       `json:"quarantineSideEffects"`
	Note                  string     `json:"note,omitempty"`
}

// CloneStatus tracks one sanitized clone execution.
type CloneStatus struct {
	ID                    string    `json:"id"`
	Mode                  CloneMode `json:"mode"`
	State                 string    `json:"state"` // running | completed | failed
	TargetDriver          string    `json:"targetDriver"`
	TargetSummary         string    `json:"targetSummary"`
	ClonedCollections     int       `json:"clonedCollections"`
	ClonedDocuments       int64     `json:"clonedDocuments"`
	AnonymizedRecords     int64     `json:"anonymizedRecords"`
	QuarantinedIntegrations []string `json:"quarantinedIntegrations,omitempty"`
	Error                 string    `json:"error,omitempty"`
	ActorAccountID        string    `json:"actorAccountId,omitempty"`
	StartedAt             int64     `json:"startedAt"`
	CompletedAt           int64     `json:"completedAt,omitempty"`
}

// ExplorerCollectionSummary reports read-only schema, count, and index metadata for the High-Sec Data Explorer.
type ExplorerCollectionSummary struct {
	Owner      string   `json:"owner"`
	StoreID    string   `json:"storeId"`
	Driver     string   `json:"driver"`
	Collection string   `json:"collection"`
	Count      int64    `json:"count"`
	Indexes    []string `json:"indexes"`
}

// ExplorerQueryRequest specifies a bounded, strictly read-only inspection query in the Data Explorer.
type ExplorerQueryRequest struct {
	Owner      string `json:"owner,omitempty"`
	Collection string `json:"collection"`
	RecordID   string `json:"recordId,omitempty"`
	FilterKey  string `json:"filterKey,omitempty"`
	FilterVal  string `json:"filterVal,omitempty"`
	Limit      int    `json:"limit,omitempty"`
	Offset     int    `json:"offset,omitempty"`
}

// ExplorerQueryResult returns credential/PII-redacted records for High-Sec online diagnostics.
type ExplorerQueryResult struct {
	Owner          string           `json:"owner"`
	StoreID        string           `json:"storeId"`
	Driver         string           `json:"driver"`
	Collection     string           `json:"collection"`
	Total          int64            `json:"total"`
	RedactedFields int              `json:"redactedFields"`
	Records        []map[string]any `json:"records"`
}

// GovernanceManager is the extended autonomous storage pool, remote control-store bootstrap,
// keyring rotation, panoramic backup, live cluster migration control, sanitized clone, and
// High-Sec read-only Data Explorer interface implemented by system.storage.manager.
type GovernanceManager interface {
	Manager

	// Storage Pools & Autonomous Node Health
	UpsertPool(ctx context.Context, pool StoragePool, expectedVersion *int64, actor, note string) (TopologyView, error)
	DeletePool(ctx context.Context, poolID string, expectedVersion *int64, actor, note string) (TopologyView, error)
	NodeHealthStatuses() []NodeHealthView
	SetNodeCordon(ctx context.Context, storeID string, cordoned bool, actor, note string) (NodeHealthView, error)

	// Remote Control-Plane ConfigStore Migration & Keyring Rotation
	MigrateControlStore(ctx context.Context, req ControlMigrationRequest, actor string) (ControlMigrationResult, error)
	KeyringStatus(ctx context.Context) (KeyringStatus, error)
	RotateMasterKey(ctx context.Context, newKeyID string, actor, note string) (KeyRotationResult, error)

	// Live Migration v2 Lifecycle Control (Pause / Resume / Cancel / Rollback)
	ControlMigration(ctx context.Context, id string, action MigrationAction, throttleBps int64, actor string) (MigrationStatus, error)

	// Panoramic Snapshots, Scheduled Backup Policy & Restore
	GetBackupPolicy(ctx context.Context) (BackupPolicy, error)
	UpdateBackupPolicy(ctx context.Context, policy BackupPolicy, actor, note string) (BackupPolicy, error)
	CreateBackup(ctx context.Context, req BackupRequest, actor string) (BackupRecord, error)
	ListBackups(ctx context.Context, limit int) ([]BackupRecord, error)
	RestoreBackup(ctx context.Context, backupID string, actor string) (BackupRecord, error)

	// Sanitized Environment Cloning
	StartClone(ctx context.Context, req CloneRequest, actor string) (CloneStatus, error)
	ListClones(ctx context.Context, limit int) ([]CloneStatus, error)

	// High-Sec Read-Only Data Explorer & Snapshot Export
	ListExplorerCollections(ctx context.Context) ([]ExplorerCollectionSummary, error)
	QueryExplorerRecords(ctx context.Context, req ExplorerQueryRequest) (ExplorerQueryResult, error)
}

// DataStoreGovernance is provided by system.datastore.coordinator ("datastore.governance@1")
// so system.storage.manager can orchestrate node health, live migration controls, panoramic
// datastore snapshots, sanitized clones, and read-only explorer queries without importing any DB SDK.
type DataStoreGovernance interface {
	NodeHealthStatuses() []NodeHealthView
	SetNodeCordon(storeID string, cordoned bool) (NodeHealthView, bool)
	ControlMigration(ctx context.Context, id string, action MigrationAction, throttleBps int64, actor string, onRollback func(ctx context.Context, mig MigrationStatus) error) (MigrationStatus, error)
	ExportPanoramicDatastores(ctx context.Context, destDir string) (stores []string, collections int, docs int64, err error)
	VerifyPanoramicDatastores(ctx context.Context, srcDir string) error
	RestorePanoramicDatastores(ctx context.Context, srcDir string) error
	CloneToEndpoint(ctx context.Context, req CloneRequest) (collections int, docs int64, anonymized int64, err error)
	ListExplorerCollections(ctx context.Context) ([]ExplorerCollectionSummary, error)
	QueryExplorerRecords(ctx context.Context, req ExplorerQueryRequest) (ExplorerQueryResult, error)
}

// BlobMigrationProgress reports streaming copy counters during an online blob store migration.
type BlobMigrationProgress struct {
	CopiedObjects int64
	CopiedBytes   int64
}

// BlobMigrator is contributed passively by object storage integrations to slot "storage.blob-migrators@1"
// so system.storage.manager can execute online blob store migrations (local <-> remote object store)
// without importing any vendor SDK in the system quadrant.
type BlobMigrator struct {
	ID         string
	HasObjects func(ctx context.Context, ep Endpoint) (bool, error)
	CopyAll    func(ctx context.Context, src, dst Endpoint, throttleBytesPerSec int64, onProgress func(BlobMigrationProgress) error) (BlobMigrationProgress, error)
}

// BlobMigratorSink collects passive BlobMigrator contributions during assembly.
type BlobMigratorSink interface {
	AddBlobMigrator(BlobMigrator) error
}

// WriteFreeze coordinates cross-process datastore write fencing via controlconfig before Stage 4
// final delta verification, sequence floor transfer, and topology cutover.
type WriteFreeze struct {
	Token         string   `json:"token"`
	ScopeKind     string   `json:"scopeKind"`
	Target        string   `json:"target"`
	SourceStoreID string   `json:"sourceStoreId"`
	SharedOwners  []string `json:"sharedOwners,omitempty"`
	ExpiresAt     int64    `json:"expiresAt"`
}

// Active reports whether f represents a live non-expired write freeze at nowMs.
func (f WriteFreeze) Active(nowMs int64) bool {
	return strings.TrimSpace(f.Token) != "" &&
		strings.TrimSpace(f.SourceStoreID) != "" &&
		(f.ExpiresAt <= 0 || f.ExpiresAt > nowMs)
}

// Clone returns an isolated deep copy of f.
func (f WriteFreeze) Clone() WriteFreeze {
	out := f
	if f.SharedOwners != nil {
		out.SharedOwners = slices.Clone(f.SharedOwners)
	}
	return out
}

// WriteFreezeRouter is implemented by DynamicRouter so system.datastore can fence and drain
// sibling-process writes on a retiring SourceStoreID synchronously when controlconfig syncs.
type WriteFreezeRouter interface {
	Router
	SubscribeWriteFreeze(fn func(ctx context.Context, freeze WriteFreeze) error) (initial WriteFreeze, unsubscribe func())
}

// BlobQuotaStatus summarizes live tracked byte usage against an object store's configured SoftQuotaGB.
type BlobQuotaStatus struct {
	StoreID        string
	UsedBytes      int64
	SoftQuotaBytes int64
	UsedPct        float64
	FreeBytes      int64
	Exceeded       bool
}

// BlobQuotaReporter is optionally implemented by objectstore.Store facades to expose SoftQuotaGB telemetry.
type BlobQuotaReporter interface {
	BlobQuotaStatuses() []BlobQuotaStatus
}
