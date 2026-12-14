// Package api declares neutral persistence contracts for system update sources, targets, and lifecycle operations.
package api

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
)

type SourceRecord struct {
	NodeID             string
	Mode               string
	CustomFeedURL      string
	Channel            string
	AuthMode           string
	BearerToken        string `json:"-"`
	SecretResource     string
	LastSequence       uint64
	UpdatedByAccountID string
	UpdatedAt          time.Time
}

// RemoteWebhookConfig configures HMAC-signed outbound dispatch, feedback authentication, and pull convergence probes.
type RemoteWebhookConfig struct {
	ApplyWebhookURL    string
	RollbackWebhookURL string
	StatusProbeURL     string
	VersionProbeURL    string
	VersionJSONPath    string
	AuthMode           string
	HMACSecret         string `json:"-"`
	SecretResource     string
	HasHMACSecret      bool
}

// TargetRecord describes one dynamically configurable service update target and its bound execution driver and hooks.
type TargetRecord struct {
	TargetID           string
	DisplayName        string
	Component          string
	Driver             release.TargetDriver
	BatchOrder         int
	CurrentVersion     string
	MatchProfile       string
	MatchOS            string
	MatchArch          string
	MatchLabels        map[string]string
	ManagedDaemons     []string
	ServeStatic        bool
	SpaFallback        bool
	ReloadHint         string
	RetainGenerations  int
	Remote             *RemoteWebhookConfig
	Hooks              *release.LifecycleHooks
	UpdatedByAccountID string
	UpdatedAt          time.Time
}

// TargetProgressSnapshot tracks the live lifecycle phase and progress metrics for a single target within an OperationRecord.
type TargetProgressSnapshot struct {
	TargetID         string
	Component        string
	Driver           release.TargetDriver
	BatchIndex       int
	FromVersion      string
	TargetVersion    string
	ResourceID       string
	Phase            release.ExecutionPhase
	Status           string
	Percent          int
	DownloadedBytes  int64
	TotalBytes       int64
	SpeedBytesPerSec int64
	ActiveURL        string
	ObservedVersion  string
	ReasonCode       string
	Summary          string
	LeaseExpiresAt   *time.Time
	UpdatedAt        time.Time
}

type OperationRecord struct {
	OperationID     string
	Action          string
	Channel         string
	FromVersion     string
	TargetVersion   string
	Status          string
	CurrentBatch    int
	TotalBatches    int
	Percent         int
	CancelRequested bool
	LastReceiptSeq  uint64
	FailureReason   string
	ActorAccountID  string
	Targets         []TargetProgressSnapshot
	Receipts        []release.PhaseReceipt
	CreatedAt       time.Time
	CompletedAt     *time.Time
}

type Store interface {
	LoadConfig(ctx context.Context) (SourceRecord, bool, error)
	SaveConfig(ctx context.Context, rec SourceRecord) error
	AdvanceSequenceWatermark(ctx context.Context, seq uint64) error

	ListTargets(ctx context.Context) ([]TargetRecord, error)
	GetTarget(ctx context.Context, targetID string) (TargetRecord, bool, error)
	UpsertTarget(ctx context.Context, target TargetRecord) error
	DeleteTarget(ctx context.Context, targetID string) (bool, error)

	CreateOperation(ctx context.Context, op OperationRecord) error
	GetOperation(ctx context.Context, operationID string) (OperationRecord, bool, error)
	UpdateOperation(ctx context.Context, op OperationRecord) error
	ListPendingOperations(ctx context.Context) ([]OperationRecord, error)
	ReconcilePendingOperations(ctx context.Context, activeVersion, rolledBackFrom, failureReason string, transitionAt time.Time) error
	ListOperations(ctx context.Context, page, pageSize int) ([]OperationRecord, int64, error)
}
