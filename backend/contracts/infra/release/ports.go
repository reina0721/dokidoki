package release

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrorKind categorizes release feed, lifecycle script, and host generation failures without leaking internal messages.
type ErrorKind uint8

const (
	ErrInvalidEndpoint ErrorKind = iota + 1
	ErrBlockedAddress
	ErrUpstreamUnavailable
	ErrArtifactNotFound
	ErrUntrustedSignature
	ErrExpiredFeed
	ErrReplaySequence
	ErrInvalidContract
	ErrAmbiguousResource
	ErrTargetPlatformMissing
	ErrHostNotManaged
	ErrOperationBusy
	ErrReleaseNotStaged
	ErrScriptNotAllowed
	ErrScriptExecutionFailed
)

// Error wraps a classified release error kind with internal diagnostic detail for logs only.
type Error struct {
	Kind   ErrorKind
	Detail string
}

func (e *Error) Error() string {
	return e.Detail
}

func NewError(kind ErrorKind, detail string) *Error {
	return &Error{Kind: kind, Detail: detail}
}

func ClassifyError(err error) (ErrorKind, bool) {
	var re *Error
	if errors.As(err, &re) && re != nil {
		return re.Kind, true
	}
	return 0, false
}

// AuthKind identifies optional credential attachment for private update feeds.
type AuthKind string

const (
	AuthNone   AuthKind = "none"
	AuthBearer AuthKind = "bearer"
)

// Endpoint describes a resolved update index source target for check or download operations.
type Endpoint struct {
	URL           string
	Channel       string
	Auth          AuthKind
	BearerToken   string `json:"-"`
	MinSequence   uint64
	RequireExpiry bool
}

// VerifiedIndex holds a cryptographically verified UpdateIndex and the expanded releases for Endpoint.Channel.
type VerifiedIndex struct {
	Index           UpdateIndex
	Channel         string
	LatestVersion   string
	Releases        []ReleaseEntry
	EffectiveDocURL string
	EffectiveBase   string
	MatchedKeyID    string
	RawJSON         []byte
}

// TransferProgressFunc receives throttled byte-transfer progress during streaming downloads.
type TransferProgressFunc func(downloadedBytes, totalBytes int64, activeURL string)

// FeedClient fetches and cryptographically verifies Universal Update Schema v2 documents and resources.
type FeedClient interface {
	TrustedKeyIDs() []string
	DefaultFeedURL() string
	FetchIndex(ctx context.Context, ep Endpoint) (VerifiedIndex, error)
	FetchText(ctx context.Context, ep Endpoint, effectiveDocURL, schemaBaseURL, targetURI string, maxBytes int64) (string, error)
	ResolveResourceURLs(ctx context.Context, effectiveDocURL, schemaBaseURL string, res ResourceSpec) ([]string, error)
	DownloadResource(ctx context.Context, ep Endpoint, effectiveDocURL, schemaBaseURL string, res ResourceSpec, dst io.Writer, onProgress TransferProgressFunc) (usedURL string, err error)
}

// HostMode indicates whether the current deployment supports supervised daemon generation switching.
type HostMode string

const (
	ModeDisabled HostMode = "disabled"
	ModeAdvisory HostMode = "advisory"
	ModeManaged  HostMode = "managed"
)

// LifecyclePhase represents the current state of the host generation switcher.
type LifecyclePhase string

const (
	PhaseIdle            LifecyclePhase = "idle"
	PhaseStaging         LifecyclePhase = "staging"
	PhasePendingSwitch   LifecyclePhase = "pending_switch"
	PhaseVerifyingHealth LifecyclePhase = "verifying_health"
	PhaseSucceeded       LifecyclePhase = "succeeded"
	PhaseRolledBack      LifecyclePhase = "rolled_back"
	PhaseFailed          LifecyclePhase = "failed"
)

// HostStatus snapshots the current host runtime mode, active generation, managed daemons, and rollback history.
type HostStatus struct {
	Mode               HostMode       `json:"mode"`
	Stamp              Stamp          `json:"stamp"`
	ActiveVersion      string         `json:"activeVersion"`
	ActiveMinRollback  string         `json:"activeMinRollback,omitempty"`
	PreviousVersion    string         `json:"previousVersion,omitempty"`
	ManagedDaemons     []string       `json:"managedDaemons,omitempty"`
	Phase              LifecyclePhase `json:"phase"`
	PendingVersion     string         `json:"pendingVersion,omitempty"`
	PendingOperationID string         `json:"pendingOperationId,omitempty"`
	LastTransitionAt   *time.Time     `json:"lastTransitionAt,omitempty"`
	LastRolledBackFrom string         `json:"lastRolledBackFrom,omitempty"`
	LastFailureReason  string         `json:"lastFailureReason,omitempty"`
	CachedVersions     []string       `json:"cachedVersions"`
	BundleHostingReady bool           `json:"bundleHostingReady"`
	ScriptsAvailable   int            `json:"scriptsAvailable"`
}

// StageGenerationCommit supplies the verified release resource metadata and signed index proof for staging a daemon generation.
type StageGenerationCommit struct {
	Version            string
	Channel            string
	PublishedAt        time.Time
	SourceRevision     string
	MinUpgradeFrom     string
	MinRollbackVersion string
	Resource           ResourceSpec
	SignedIndexRaw     []byte
	SignedDetachedSig  []byte
}

// SwitchIntent requests the host supervisor to switch daemon generations and record per-phase NDJSON receipts.
type SwitchIntent struct {
	OperationID    string          `json:"operationId"`
	TargetID       string          `json:"targetId,omitempty"`
	Component      string          `json:"component,omitempty"`
	Action         ActionKind      `json:"action"`
	TargetVersion  string          `json:"targetVersion"`
	ManagedDaemons []string        `json:"managedDaemons,omitempty"`
	Hooks          *LifecycleHooks `json:"hooks,omitempty"`
	RequestedAt    time.Time       `json:"requestedAt"`
}

// HostAgent manages local daemon generations, immutable hosted static bundle directories, and allowlisted lifecycle scripts.
type HostAgent interface {
	Status(ctx context.Context) (HostStatus, error)
	HasCachedGeneration(ctx context.Context, version string) (GenerationRecord, bool, error)
	StageGeneration(ctx context.Context, commit StageGenerationCommit, stream func(dst io.Writer) error) (GenerationRecord, error)
	RequestSwitch(ctx context.Context, intent SwitchIntent) error
	ReadSwitchReceipts(ctx context.Context, operationID string) ([]PhaseReceipt, error)

	BundleStatus(ctx context.Context, targetID string) (HostedBundleStatus, error)
	StageHostedBundle(ctx context.Context, targetID, version string, res ResourceSpec, stream func(dst io.Writer) error) (stagedDir string, err error)
	ActivateHostedBundle(ctx context.Context, targetID, version string, retain int) (previousVersion string, activeDir string, err error)
	RollbackHostedBundle(ctx context.Context, targetID, targetVersion string) (activeDir string, err error)
	ResolveHostedBundleDir(targetID string) (activeDir string, activeVersion string, ok bool)

	ListScripts(ctx context.Context) ([]ScriptDescriptor, error)
	ExecuteScript(ctx context.Context, req ScriptExecRequest) (ScriptExecResult, error)
}
