package runtimecfg

import (
	"context"
	"encoding/json"
	"errors"
)

var (
	ErrNotFound         = errors.New("runtimecfg: record not found")
	ErrAlreadyExists    = errors.New("runtimecfg: record already exists")
	ErrRevisionNotFound = errors.New("runtimecfg: revision not found")
	ErrVersionConflict  = errors.New("runtimecfg: version conflict")
	ErrFieldLockedLocal = errors.New("runtimecfg: field locked by local bootstrap policy")
	ErrInvalidInput     = errors.New("runtimecfg: invalid input")
	ErrUnavailable      = errors.New("runtimecfg: control store unavailable")
)

// NamespaceRecord stores the active configuration document for one namespace.
type NamespaceRecord struct {
	Namespace      string
	Version        int64
	Values         map[string]any
	RawJSON        []byte
	UpdatedBy      string
	ChangeNote     string
	UpdatedAtMilli int64
}

// NamespaceRevision stores one immutable historical snapshot of a namespace.
type NamespaceRevision struct {
	Namespace      string
	Version        int64
	Values         map[string]any
	RawJSON        []byte
	ActorAccountID string
	ChangeNote     string
	Action         string // "update" or "rollback"
	RestoredFrom   int64
	CreatedAtMilli int64
}

// PutNamespaceOptions controls CAS validation and audit metadata for namespace updates.
type PutNamespaceOptions struct {
	ExpectedVersion *int64 // When non-nil, enforces optimistic locking against stored version.
	ActorAccountID  string
	ChangeNote      string
}

// FeatureFlag describes a runtime feature flag with rollout, targeting, and kill-switch.
type FeatureFlag struct {
	Key            string
	Description    string
	Enabled        bool
	KillSwitch     bool
	RolloutPercent int
	AllowRoles     []string
	AllowUIDs      []int64
	DenyUIDs       []int64
	Variant        string
	Version        int64
	UpdatedBy      string
	CreatedAtMilli int64
	UpdatedAtMilli int64
}

// FeatureFlagRevision stores an immutable historical snapshot of a feature flag.
type FeatureFlagRevision struct {
	Key            string
	Version        int64
	Snapshot       FeatureFlag
	ActorAccountID string
	Action         string // "create", "update", "kill_switch", "delete"
	Reason         string
	CreatedAtMilli int64
}

// CreateFlagInput supplies the initial fields for a new feature flag.
type CreateFlagInput struct {
	Key            string
	Description    string
	Enabled        bool
	KillSwitch     bool
	RolloutPercent int
	AllowRoles     []string
	AllowUIDs      []int64
	DenyUIDs       []int64
	Variant        string
	ActorAccountID string
	Reason         string
}

// PatchFlagInput applies partial updates to an existing feature flag.
type PatchFlagInput struct {
	Description    *string
	Enabled        *bool
	KillSwitch     *bool
	RolloutPercent *int
	AllowRoles     *[]string
	AllowUIDs      *[]int64
	DenyUIDs       *[]int64
	Variant        *string
	ActorAccountID string
	Reason         string
}

// ClusterStatus summarizes this replica's control-plane synchronization watermark.
type ClusterStatus struct {
	AppliedSeq      int64  `json:"appliedSeq"`
	RestartRequired bool   `json:"restartRequired"`
	StoreID         string `json:"storeId"`
	Driver          string `json:"driver"`
}

// ValidationIssue describes one field-level schema or local-lock validation error.
type ValidationIssue struct {
	Field  string
	Code   string
	Params map[string]any
}

// ValidationError carries structured schema validation failures back to transport adapters.
type ValidationError struct {
	Issues []ValidationIssue
}

func (e *ValidationError) Error() string {
	return "runtimecfg validation failed"
}

// AdminStore is the control-plane management contract provided by system/controlconfig
// and exposed to Console clients via domains/site/runtimeconfig.
type AdminStore interface {
	SnapshotProvider
	FlagEvaluator

	ListSchemas() []SchemaSpec
	LookupSchema(namespace string) (SchemaSpec, bool)
	ClusterStatus() ClusterStatus
	Reload(ctx context.Context) (ClusterStatus, error)

	GetNamespace(ctx context.Context, namespace string) (NamespaceRecord, bool, error)
	PutNamespace(ctx context.Context, namespace string, values map[string]any, opts PutNamespaceOptions) (NamespaceRecord, error)
	ListNamespaceRevisions(ctx context.Context, namespace string, page, pageSize int) ([]NamespaceRevision, int64, error)
	RollbackNamespace(ctx context.Context, namespace string, targetVersion int64, actorAccountID, changeNote string) (NamespaceRecord, error)

	ListFlags(ctx context.Context, page, pageSize int) ([]FeatureFlag, int64, error)
	GetFlag(ctx context.Context, key string) (FeatureFlag, bool, error)
	CreateFlag(ctx context.Context, in CreateFlagInput) (FeatureFlag, error)
	UpdateFlag(ctx context.Context, key string, in PatchFlagInput) (FeatureFlag, error)
	DeleteFlag(ctx context.Context, key, actorAccountID, reason string) error
	SetKillSwitch(ctx context.Context, key string, active bool, actorAccountID, reason string) (FeatureFlag, error)
}

// KeyringController is an optional capability on AdminStore supporting zero-downtime
// online master-key keyring rotation and live ControlStore migration/export.
type KeyringController interface {
	KeyringInfo() (activeKeyID string, loadedKeyIDs []string, lastRotatedAt int64)
	RotateKey(ctx context.Context, newKeyID, newRawMasterKey, actorAccountID, note string) (reencrypted int, err error)
	MigrateBackend(ctx context.Context, target any, actorAccountID, note string) (migratedNamespaces int, migratedFlags int, err error)
}

// SealedNamespaceSnapshot carries the raw persisted (ciphertext-sealed) JSON document
// for one control-plane namespace so disaster-recovery backups preserve encrypted secrets
// without exposing plaintext credentials over public redacted AdminStore GET endpoints.
type SealedNamespaceSnapshot struct {
	Namespace      string          `json:"namespace"`
	Version        int64           `json:"version"`
	RawSealedJSON  json.RawMessage `json:"rawSealedJson"`
	UpdatedBy      string          `json:"updatedBy,omitempty"`
	ChangeNote     string          `json:"changeNote,omitempty"`
	UpdatedAtMilli int64           `json:"updatedAtMilli,omitempty"`
}

// SealedBackupStore is an optional capability on AdminStore allowing panoramic backup/restore
// to export and restore raw sealed namespace documents losslessly across clean-node restores.
type SealedBackupStore interface {
	ExportSealedNamespaces(ctx context.Context) (activeKeyID string, snapshots []SealedNamespaceSnapshot, err error)
	RestoreSealedNamespaces(ctx context.Context, snapshots []SealedNamespaceSnapshot, actorAccountID string) error
}

// CloneValues returns a JSON-safe deep copy of src.
func CloneValues(src map[string]any) map[string]any {
	if len(src) == 0 {
		return map[string]any{}
	}
	raw, err := json.Marshal(src)
	if err != nil {
		out := make(map[string]any, len(src))
		for k, v := range src {
			out[k] = v
		}
		return out
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}
