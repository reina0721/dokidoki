// Package control implements language- and transport-agnostic system update orchestration,
// multi-target driver execution, remote webhook convergence, and live lifecycle receipt streaming.
package control

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/api"
)

type Outcome uint8

const (
	OutcomeOK Outcome = iota
	OutcomeInvalidSource
	OutcomeInvalidVersion
	OutcomeInvalidTarget
	OutcomeScriptNotAllowed
	OutcomeInvalidFeedback
	OutcomeUnauthorizedCallback
	OutcomeSourceNotConfigured
	OutcomeHostNotManaged
	OutcomeOperationBusy
	OutcomeOperationNotCancellable
	OutcomeAlreadyOnVersion
	OutcomeActionDirectionMismatch
	OutcomeUpgradeBaseTooOld
	OutcomeUpgradeBlockedSource
	OutcomeReleaseRetracted
	OutcomeRolloutHold
	OutcomeIncompatiblePeer
	OutcomeRollbackBlockedBySchema
	OutcomePreUpdateBackupFailed
	OutcomeVersionNotFound
	OutcomeTargetNotFound
	OutcomeOperationNotFound
	OutcomeBundleNotHosted
	OutcomeTargetMissing
	OutcomeAmbiguousResource
	OutcomeBlockedAddress
	OutcomeUntrustedSignature
	OutcomeFeedExpired
	OutcomeInvalidContract
	OutcomeScriptExecutionFailed
	OutcomeFeedUnavailable
	OutcomeServiceUnavailable
)

type SourceRecord = api.SourceRecord
type TargetRecord = api.TargetRecord
type RemoteWebhookConfig = api.RemoteWebhookConfig
type TargetProgressSnapshot = api.TargetProgressSnapshot
type OperationRecord = api.OperationRecord
type Store = api.Store

// HTTPPoster sends one bounded anti-SSRF HTTP POST request without exposing net/http to domain control logic.
type HTTPPoster func(ctx context.Context, targetURL string, headers map[string]string, body []byte, timeout time.Duration) (statusCode int, err error)

// HTTPGetter sends one bounded anti-SSRF HTTP GET request without exposing net/http to domain control logic.
type HTTPGetter func(ctx context.Context, targetURL string, maxBytes int64, timeout time.Duration) (statusCode int, body []byte, err error)

type SourceView struct {
	NodeID         string
	Mode           string
	EffectiveURL   string
	CustomFeedURL  string
	Channel        string
	AuthMode       string
	SecretResource string
	HasCredentials bool
	TrustedKeyIDs  []string
	LastSequence   uint64
	UpdatedAt      *time.Time
}

type SaveSourceInput struct {
	Mode           string
	CustomFeedURL  string
	Channel        string
	AuthMode       string
	BearerToken    string `json:"-"`
	SecretResource string
}

type VerifySourceResult struct {
	Channel            string
	Sequence           uint64
	LatestVersion      string
	MatchedKeyID       string
	EffectiveBaseURL   string
	TargetPlatform     string
	TargetPresent      bool
	MatchedTargetCount int
	ActiveTargetCount  int
	ReleaseCount       int
}

type SaveTargetInput struct {
	DisplayName       string
	Component         string
	Driver            release.TargetDriver
	BatchOrder        int
	CurrentVersion    string
	MatchProfile      string
	MatchOS           string
	MatchArch         string
	MatchLabels       map[string]string
	ManagedDaemons    []string
	ServeStatic       bool
	SpaFallback       bool
	ReloadHint        string
	RetainGenerations int
	Remote            *RemoteWebhookConfig
	Hooks             *release.LifecycleHooks
}

type TargetView struct {
	TargetRecord
	Persisted       bool
	CachedVersions  []string
	PreviousVersion string
}

type TargetCandidateMatch struct {
	TargetID        string
	Component       string
	Driver          release.TargetDriver
	Matched         bool
	ResourceID      string
	ResourceVersion string
	Format          string
	SizeBytes       int64
	LocallyCached   bool
}

type CandidateView struct {
	Version                string
	PublishedAt            time.Time
	Action                 release.ActionKind
	Allowed                bool
	BlockReason            string
	Urgency                string
	Breaking               bool
	RequiresManualApproval bool
	RolloutPercentage      int
	RolloutEligible        bool
	AllowManualBypass      bool
	Retracted              bool
	RetractReason          string
	RedirectVersion        string
	SteppingStone          string
	MinUpgradeFrom         string
	MinRollbackVersion     string
	MigrationNotice        string
	ReleaseNote            string
	TargetAvailable        bool
	LocallyCached          bool
	MatchedTargets         []TargetCandidateMatch
}

type CheckResult struct {
	Channel        string
	Sequence       uint64
	LatestVersion  string
	ActiveVersion  string
	TargetPlatform string
	Releases       []CandidateView
}

type StagedTargetSummary struct {
	TargetID      string
	Component     string
	Driver        release.TargetDriver
	ResourceID    string
	Format        string
	SHA256        string
	SizeBytes     int64
	BinaryCount   int
	UsedURL       string
	AlreadyCached bool
}

type StageResult struct {
	Version        string
	Channel        string
	TargetPlatform string
	ArchiveSHA256  string
	ArchiveBytes   int64
	BinaryCount    int
	Targets        []StagedTargetSummary
}

type ApplyInput struct {
	Action              string
	Version             string
	TargetIDs           []string
	BypassRollout       bool
	SkipPreUpdateBackup bool
}

type RemoteFeedbackInput struct {
	TargetID         string
	Seq              uint64
	Phase            release.ExecutionPhase
	Status           release.PhaseStatus
	Percent          int
	DownloadedBytes  int64
	TotalBytes       int64
	SpeedBytesPerSec int64
	StepCurrent      int
	StepTotal        int
	ObservedVersion  string
	ReasonCode       string
	Summary          string
	LeaseSeconds     int
}

type PublicTargetVersion struct {
	TargetID   string
	Component  string
	Version    string
	ReloadHint string
}

type PublicLifecycleView struct {
	State         string
	ServerVersion string
	ReloadHint    string
	Targets       []PublicTargetVersion
	UpdatedAt     time.Time
}

type HostedFileResult struct {
	FilePath      string
	ContentType   string
	BundleVersion string
}

// StreamEventType classifies live SSE frames emitted for an update operation.
type StreamEventType string

const (
	StreamEventSnapshot           StreamEventType = "snapshot"
	StreamEventPhaseReceipt       StreamEventType = "phase_receipt"
	StreamEventHandoverRestarting StreamEventType = "handover_restarting"
	StreamEventCompleted          StreamEventType = "completed"
)

// OperationStreamEvent represents a sequenced live progress frame for SSE subscribers.
type OperationStreamEvent struct {
	Seq       uint64
	Type      StreamEventType
	Operation OperationRecord
	Receipt   *release.PhaseReceipt
}

type Result[T any] struct {
	Value              T
	Outcome            Outcome
	MinUpgradeFrom     string
	MinRollbackVersion string
	TargetPlatform     string
	Version            string
	PeerComponent      string
	PeerConstraint     string
	Err                error
}
