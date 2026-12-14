package release

import "time"

// TargetDriver specifies the pluggable execution strategy bound to an update target.
type TargetDriver string

const (
	DriverDisabled        TargetDriver = "disabled"
	DriverObserveOnly     TargetDriver = "observe_only"
	DriverManagedDaemon   TargetDriver = "managed_daemon"
	DriverHostedDirectory TargetDriver = "hosted_directory"
	DriverCustomScript    TargetDriver = "custom_script"
	DriverRemoteWebhook   TargetDriver = "remote_webhook"
)

func ValidTargetDriver(d TargetDriver) bool {
	switch d {
	case DriverDisabled, DriverObserveOnly, DriverManagedDaemon, DriverHostedDirectory, DriverCustomScript, DriverRemoteWebhook:
		return true
	default:
		return false
	}
}

// ExecutionPhase enumerates the canonical 8-stage update lifecycle plus 2 rollback recovery stages.
type ExecutionPhase string

const (
	ExecPhasePreflight         ExecutionPhase = "preflight"
	ExecPhaseFetching          ExecutionPhase = "fetching"
	ExecPhaseVerifyingArtifact ExecutionPhase = "verifying_artifact"
	ExecPhaseStaging           ExecutionPhase = "staging"
	ExecPhaseDraining          ExecutionPhase = "draining"
	ExecPhaseSwitching         ExecutionPhase = "switching"
	ExecPhaseVerifyingHealth   ExecutionPhase = "verifying_health"
	ExecPhasePostSwitch        ExecutionPhase = "post_switch"
	ExecPhaseRollingBack       ExecutionPhase = "rolling_back"
	ExecPhaseVerifyingRollback ExecutionPhase = "verifying_rollback"
)

func ValidExecutionPhase(p ExecutionPhase) bool {
	switch p {
	case ExecPhasePreflight,
		ExecPhaseFetching,
		ExecPhaseVerifyingArtifact,
		ExecPhaseStaging,
		ExecPhaseDraining,
		ExecPhaseSwitching,
		ExecPhaseVerifyingHealth,
		ExecPhasePostSwitch,
		ExecPhaseRollingBack,
		ExecPhaseVerifyingRollback:
		return true
	default:
		return false
	}
}

// PhaseStatus describes the real-time or terminal status of one ExecutionPhase.
type PhaseStatus string

const (
	PhaseStatusRunning   PhaseStatus = "running"
	PhaseStatusSucceeded PhaseStatus = "succeeded"
	PhaseStatusWarning   PhaseStatus = "warning"
	PhaseStatusSkipped   PhaseStatus = "skipped"
	PhaseStatusFailed    PhaseStatus = "failed"
)

func ValidPhaseStatus(s PhaseStatus) bool {
	switch s {
	case PhaseStatusRunning, PhaseStatusSucceeded, PhaseStatusWarning, PhaseStatusSkipped, PhaseStatusFailed:
		return true
	default:
		return false
	}
}

// PhaseReceipt is the unified lifecycle stage report emitted identically by backend-hosted
// supervisors, hosted static directory switchers, custom update scripts, and remote webhook targets.
type PhaseReceipt struct {
	OperationID      string         `json:"operationId"`
	TargetID         string         `json:"targetId"`
	Component        string         `json:"component"`
	Driver           TargetDriver   `json:"driver,omitempty"`
	Seq              uint64         `json:"seq"`
	Phase            ExecutionPhase `json:"phase"`
	Status           PhaseStatus    `json:"status"`
	Percent          int            `json:"percent,omitempty"`
	DownloadedBytes  int64          `json:"downloadedBytes,omitempty"`
	TotalBytes       int64          `json:"totalBytes,omitempty"`
	SpeedBytesPerSec int64          `json:"speedBytesPerSec,omitempty"`
	StepCurrent      int            `json:"stepCurrent,omitempty"`
	StepTotal        int            `json:"stepTotal,omitempty"`
	ActiveURL        string         `json:"activeUrl,omitempty"`
	ExitCode         *int           `json:"exitCode,omitempty"`
	ProbeStreak      string         `json:"probeStreak,omitempty"`
	ObservedVersion  string         `json:"observedVersion,omitempty"`
	ReasonCode       string         `json:"reasonCode,omitempty"`
	Summary          string         `json:"summary,omitempty"`
	LeaseSeconds     int            `json:"leaseSeconds,omitempty"`
	Timestamp        time.Time      `json:"timestamp"`
	DurationMs       int64          `json:"durationMs,omitempty"`
}

// ScriptDescriptor summarizes a host-provisioned executable script discovered in UPDATE_SCRIPTS_DIR.
type ScriptDescriptor struct {
	ID        string    `json:"id"`
	Filename  string    `json:"filename"`
	SizeBytes int64     `json:"sizeBytes"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// HookFailurePolicy controls whether a lifecycle hook failure aborts and rolls back or logs a warning.
type HookFailurePolicy string

const (
	HookFailAbortRollback HookFailurePolicy = "abort_and_rollback"
	HookFailWarnContinue  HookFailurePolicy = "warn_continue"
)

// HookBinding binds a discovered host ScriptID to a specific lifecycle stage with bounded timeout and whitelisted parameters.
type HookBinding struct {
	ScriptID       string            `json:"scriptId"`
	TimeoutSeconds int               `json:"timeoutSeconds,omitempty"`
	OnFailure      HookFailurePolicy `json:"onFailure,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
}

// LifecycleHooks attaches optional custom scripts to key stages of any TargetDriver.
type LifecycleHooks struct {
	BeforeSwitch    *HookBinding `json:"beforeSwitch,omitempty"`
	Apply           *HookBinding `json:"apply,omitempty"`
	AfterSwitch     *HookBinding `json:"afterSwitch,omitempty"`
	ValidateService *HookBinding `json:"validateService,omitempty"`
	Rollback        *HookBinding `json:"rollback,omitempty"`
}

// ScriptExecRequest carries sanitized context for running a host-provisioned update script.
type ScriptExecRequest struct {
	OperationID    string
	TargetID       string
	Component      string
	Action         ActionKind
	Phase          ExecutionPhase
	FromVersion    string
	TargetVersion  string
	ArtifactPath   string
	ExtractedDir   string
	ActiveDir      string
	Binding        HookBinding
	OnPhaseReceipt func(PhaseReceipt)
}

// ScriptExecResult captures the outcome of a finished lifecycle script invocation.
type ScriptExecResult struct {
	ExitCode        int
	DurationMs      int64
	ObservedVersion string
	Summary         string
}

// HostedBundleStatus reports the active and cached immutable directory generations for a hosted_directory target.
type HostedBundleStatus struct {
	TargetID        string     `json:"targetId"`
	ActiveVersion   string     `json:"activeVersion,omitempty"`
	PreviousVersion string     `json:"previousVersion,omitempty"`
	ActiveDir       string     `json:"activeDir,omitempty"`
	CachedVersions  []string   `json:"cachedVersions"`
	LastSwitchedAt  *time.Time `json:"lastSwitchedAt,omitempty"`
}
