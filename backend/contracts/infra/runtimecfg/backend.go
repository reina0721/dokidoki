package runtimecfg

import (
	"context"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

// ChangeEvent records one durable control-plane mutation ordered by strictly increasing Seq.
type ChangeEvent struct {
	Seq           int64
	Kind          string // "namespace" or "flag"
	TargetKey     string
	TargetVersion int64
	ReloadMode    ReloadMode
	CreatedAt     int64
}

// Backend abstracts control-plane persistence across pluggable ConfigStore engines
// (embedded SQLite, PostgreSQL, or dedicated MongoDB via pluggable BackendPlugin).
type Backend interface {
	Open(ctx context.Context) error
	Close(ctx context.Context) error
	Ping(ctx context.Context) error

	GetNamespace(ctx context.Context, namespace string) (NamespaceRecord, bool, error)
	SaveNamespace(ctx context.Context, rec NamespaceRecord, rev NamespaceRevision, expectedVersion *int64, reloadMode ReloadMode) (changeSeq int64, err error)
	GetNamespaceRevision(ctx context.Context, namespace string, version int64) (NamespaceRevision, bool, error)
	ListNamespaceRevisions(ctx context.Context, namespace string, page, pageSize int) ([]NamespaceRevision, int64, error)

	ListFlags(ctx context.Context, page, pageSize int) ([]FeatureFlag, int64, error)
	GetFlag(ctx context.Context, key string) (FeatureFlag, bool, error)
	InsertFlag(ctx context.Context, flag FeatureFlag, rev FeatureFlagRevision) (changeSeq int64, err error)
	SaveFlag(ctx context.Context, flag FeatureFlag, rev FeatureFlagRevision, expectedVersion *int64) (changeSeq int64, err error)
	DeleteFlag(ctx context.Context, key string, rev FeatureFlagRevision) (changeSeq int64, err error)

	LatestChangeSeq(ctx context.Context) (int64, error)
	ListChangeEventsSince(ctx context.Context, afterSeq int64, limit int) ([]ChangeEvent, error)
}

// PushWatcher is optionally implemented by cluster-capable backends (PostgreSQL LISTEN/NOTIFY,
// MongoDB ChangeStream) to deliver low-latency wakeup signals to stateless replicas.
type PushWatcher interface {
	WatchPush(ctx context.Context, onWakeup func(seq int64)) error
}

// BackendPlugin is contributed passively to slot "controlconfig.backends@1" so external
// database drivers (such as MongoDB) remain completely optional and zero-linked in pure SQL builds.
type BackendPlugin struct {
	ID      string
	Drivers []string
	Open    func(ep storageport.Endpoint) (Backend, error)
}

// BackendSink collects pluggable ConfigStore backend drivers during assembly.
type BackendSink interface {
	AddBackend(BackendPlugin) error
}

// ControlEndpointObserver is optionally implemented by a ConfigStore service so storage.Syncer
// rebinds DynamicRouter's pinned bootstrap config endpoint when sibling processes follow an
// online control-store migration without restarting.
type ControlEndpointObserver interface {
	WatchControlEndpoint(fn func(ep storageport.Endpoint)) (unsubscribe func())
}
