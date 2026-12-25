// Package api defines the public domain contracts, data structures, and errors
// owned by the domains.riskcontrol leaf.
package api

import (
	"context"
	"errors"
	"strings"
)

const (
	EventKindView      = "view"
	EventKindLike      = "like"
	EventKindFollow    = "follow"
	EventKindLogin     = "login"
	EventKindLoginFail = "login_fail"
	EventKindRegister  = "register"
	EventKindComment   = "comment"

	IncidentKindFakeViews   = "fake_views"
	IncidentKindFakeLikes   = "fake_likes"
	IncidentKindFakeFollows = "fake_follows"

	IncidentStatusDetected   = "detected"
	IncidentStatusRolledBack = "rolled_back"
	IncidentStatusDismissed  = "dismissed"

	ActorKindAccount = "account"
	ActorKindPeer    = "peer"
	ActorKindPrefix  = "prefix"
)

var (
	ErrNotFound            = errors.New("riskcontrol: record not found")
	ErrInvalidInput        = errors.New("riskcontrol: invalid input")
	ErrInvalidState        = errors.New("riskcontrol: invalid state transition")
	ErrConflict            = errors.New("riskcontrol: concurrent state conflict")
	ErrRollbackHookMissing = errors.New("riskcontrol: counter rollback hook not registered")
	ErrCaptchaUnavailable  = errors.New("riskcontrol: human verification provider unavailable")
	ErrStorageUnavailable  = errors.New("riskcontrol: storage unavailable")
)

// NormalizeEventKind validates and canonicalizes a risk telemetry event kind.
func NormalizeEventKind(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case EventKindView:
		return EventKindView, true
	case EventKindLike:
		return EventKindLike, true
	case EventKindFollow:
		return EventKindFollow, true
	case EventKindLogin:
		return EventKindLogin, true
	case EventKindLoginFail:
		return EventKindLoginFail, true
	case EventKindRegister:
		return EventKindRegister, true
	case EventKindComment:
		return EventKindComment, true
	default:
		return "", false
	}
}

// NormalizeIncidentKind validates and canonicalizes an anti-fraud incident kind.
func NormalizeIncidentKind(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case IncidentKindFakeViews:
		return IncidentKindFakeViews, true
	case IncidentKindFakeLikes:
		return IncidentKindFakeLikes, true
	case IncidentKindFakeFollows:
		return IncidentKindFakeFollows, true
	default:
		return "", false
	}
}

// NormalizeIncidentStatus validates and canonicalizes an anti-fraud incident status.
func NormalizeIncidentStatus(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case IncidentStatusDetected:
		return IncidentStatusDetected, true
	case IncidentStatusRolledBack:
		return IncidentStatusRolledBack, true
	case IncidentStatusDismissed:
		return IncidentStatusDismissed, true
	default:
		return "", false
	}
}

// NormalizeActorKind validates and canonicalizes a quarantined actor category.
func NormalizeActorKind(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ActorKindAccount:
		return ActorKindAccount, true
	case ActorKindPeer:
		return ActorKindPeer, true
	case ActorKindPrefix:
		return ActorKindPrefix, true
	default:
		return "", false
	}
}

// TelemetryEvent captures one risk telemetry signal persisted in risk-telemetry-events.
type TelemetryEvent struct {
	EventID        string
	Kind           string
	TargetKind     string
	TargetID       string
	ActorAccountID string
	RemotePeer     string
	PeerPrefix     string
	UserAgent      string
	UAFingerprint  string
	SessionID      string
	OccurredAt     int64
	ExpiresAt      int64
}

// Incident records one anti-fraud anomaly or bot-farm finding persisted in risk-antifraud-incidents.
type Incident struct {
	IncidentID          string
	DedupeKey           string
	Kind                string
	TargetKind          string
	TargetID            string
	EstimatedFakeDelta  int64
	SuspectAccountIDs   []string
	SuspectPeerPrefixes []string
	Confidence          float64
	Reason              string
	Status              string
	WindowStart         int64
	WindowEnd           int64
	DetectedAt          int64
	UpdatedAt           int64
	ResolvedAt          *int64
	ResolvedBy          string
	ResolutionNote      string
	RollbackApplied     bool
	RollbackDelta       int64
	RollbackHookKind    string
}

// IncidentFilter narrows paginated queries on risk-antifraud-incidents.
type IncidentFilter struct {
	Status   string
	Kind     string
	Page     int
	PageSize int
}

// QuarantinedActor identifies one quarantined account, peer IP, or subnet prefix.
type QuarantinedActor struct {
	ActorKey      string
	ActorKind     string
	AccountID     string
	RemotePeer    string
	Reason        string
	IncidentID    string
	RiskScore     float64
	QuarantinedAt int64
	ExpiresAt     *int64
	UpdatedAt     int64
}

// QuarantinedFilter narrows paginated queries on risk-quarantined-actors.
type QuarantinedFilter struct {
	ActorKind string
	Page      int
	PageSize  int
}

// ChallengeGrant holds the adaptive risk evaluation and issued challenge nonce parameters.
type ChallengeGrant struct {
	Action      string
	Required    bool
	RiskScore   float64
	Reasons     []string
	Nonce       string
	ExpiresAt   int64
	ExpiresUnix int64
	TTLSeconds  int
}

// VerifyOutcome holds the outcome of verifying a human-verification challenge token.
type VerifyOutcome struct {
	Verified   bool
	Action     string
	Provider   string
	Score      float64
	Reason     string
	PassTicket string
	ExpiresAt  int64
	TTLSeconds int
}

// SweepSummary reports counters produced by one anti-fraud sweep execution.
type SweepSummary struct {
	EventsScanned    int
	IncidentsCreated int
	AutoRolledBack   int
	ActorsQuarantined int
	WindowStart      int64
	WindowEnd        int64
}

// RollbackOutcome reports the result of rolling back an anti-fraud incident.
type RollbackOutcome struct {
	Incident          Incident
	Applied           bool
	AlreadyRolledBack bool
}

// IncidentSummary aggregates server-wide incident counts, anomaly deltas, and active quarantines.
type IncidentSummary struct {
	TotalIncidents             int64
	DetectedCount              int64
	RolledBackCount            int64
	DismissedCount             int64
	TotalEstimatedFakeDelta    int64
	DetectedEstimatedFakeDelta int64
	TotalRolledBackDelta       int64
	ActiveQuarantinedCount     int64
}

// CaptchaEngine exposes adaptive risk evaluation, challenge issuance, token verification,
// and velocity signal ingestion shared between HTTP endpoints and sessionguard.
type CaptchaEngine interface {
	IssueChallenge(ctx context.Context, action, remotePeer, accountID string) (ChallengeGrant, error)
	VerifyToken(ctx context.Context, action, remotePeer, accountID, token, nonce string) (VerifyOutcome, error)
	RecordVelocity(action, remotePeer, accountID string, nowMillis int64)
}

// AntiFraudService exposes scheduled anti-fraud sweeps and idempotent admin incident actions.
type AntiFraudService interface {
	Sweep(ctx context.Context, heartbeat func(context.Context, int, string) error) (SweepSummary, error)
	RollbackIncident(ctx context.Context, incidentID, actorAccountID, reason string) (RollbackOutcome, error)
	DismissIncident(ctx context.Context, incidentID, actorAccountID, reason string) (Incident, error)
}

// WorkTrustSignal summarizes anti-fraud risk signals for one work and its creator
// over an evaluation window. Declared as an unnamed struct alias so downstream leaves
// can consume riskcontrol.trust-signals@1 via a local structural interface without
// importing domains.riskcontrol.
type WorkTrustSignal = struct {
	TargetKind         string
	TargetID           string
	CreatorAccountID   string
	FraudFactor        float64 // [0.0, 1.0]: 1.0 clean, lower when incidents/quarantine detected
	EstimatedFakeViews int64
	CreatorQuarantined bool
	IncidentCount      int
}

// TrustSignalReader exposes read-only anti-fraud trust evaluation for works and creators
// ("riskcontrol.trust-signals@1").
type TrustSignalReader interface {
	EvaluateWorkTrust(ctx context.Context, targetKind, targetID, creatorAccountID string, windowStart, windowEnd int64) (WorkTrustSignal, error)
}

// Store defines the persistence port over risk-telemetry-events, risk-antifraud-incidents,
// and risk-quarantined-actors.
type Store interface {
	InsertTelemetryEvents(ctx context.Context, events []TelemetryEvent) ([]string, error)
	ListTelemetryEvents(ctx context.Context, sinceMillis, untilMillis int64, limit int) ([]TelemetryEvent, error)

	UpsertDetectedIncident(ctx context.Context, inc Incident) (saved Incident, created bool, err error)
	GetIncident(ctx context.Context, incidentID string) (Incident, bool, error)
	ListIncidents(ctx context.Context, filter IncidentFilter) ([]Incident, int64, error)
	ClaimIncidentRollback(ctx context.Context, incidentID string, nowMillis int64) (inc Incident, alreadyRolledBack bool, err error)
	CompleteIncidentRollback(ctx context.Context, incidentID string, delta int64, hookKind, actorID, note string, nowMillis int64) (Incident, error)
	ReleaseIncidentRollbackClaim(ctx context.Context, incidentID string, nowMillis int64) error
	DismissIncident(ctx context.Context, incidentID, actorID, note string, nowMillis int64) (Incident, error)

	UpsertQuarantinedActor(ctx context.Context, actor QuarantinedActor) (QuarantinedActor, error)
	IsAnyActorQuarantined(ctx context.Context, actorKeys []string, nowMillis int64) (bool, error)
	ListQuarantinedActors(ctx context.Context, filter QuarantinedFilter) ([]QuarantinedActor, int64, error)
	DeleteQuarantinedActor(ctx context.Context, actorKey string) (bool, error)
}
