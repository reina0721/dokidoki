package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
)

type CaptchaChallengeRequest struct {
	Action string `json:"action"`
}

type CaptchaChallengeDTO struct {
	Action      string   `json:"action"`
	Required    bool     `json:"required"`
	RiskScore   float64  `json:"riskScore"`
	Reasons     []string `json:"reasons"`
	Nonce       string   `json:"nonce"`
	ExpiresAt   string   `json:"expiresAt"`
	ExpiresUnix int64    `json:"expiresUnix"`
	TTLSeconds  int      `json:"ttlSeconds"`
}

type CaptchaVerifyRequest struct {
	Action string `json:"action"`
	Token  string `json:"token"`
	Nonce  string `json:"nonce,omitempty"`
}

type CaptchaVerifyDTO struct {
	Verified   bool    `json:"verified"`
	Action     string  `json:"action"`
	Provider   string  `json:"provider"`
	Score      float64 `json:"score"`
	PassTicket string  `json:"passTicket"`
	ExpiresAt  string  `json:"expiresAt"`
	TTLSeconds int     `json:"ttlSeconds"`
}

type TelemetryEventInput struct {
	Kind       string `json:"kind"`
	TargetKind string `json:"targetKind,omitempty"`
	TargetID   string `json:"targetId,omitempty"`
	SessionID  string `json:"sessionId,omitempty"`
	UserAgent  string `json:"userAgent,omitempty"`
	OccurredAt string `json:"occurredAt,omitempty"`
}

type IngestEventsRequest struct {
	Kind       string                `json:"kind,omitempty"`
	TargetKind string                `json:"targetKind,omitempty"`
	TargetID   string                `json:"targetId,omitempty"`
	SessionID  string                `json:"sessionId,omitempty"`
	UserAgent  string                `json:"userAgent,omitempty"`
	OccurredAt string                `json:"occurredAt,omitempty"`
	Events     []TelemetryEventInput `json:"events,omitempty"`
}

type IngestEventsDTO struct {
	Accepted int      `json:"accepted"`
	EventIDs []string `json:"eventIds"`
}

type IncidentActionRequest struct {
	Reason string `json:"reason,omitempty"`
}

type IncidentDTO struct {
	IncidentID          string   `json:"incidentId"`
	Kind                string   `json:"kind"`
	TargetKind          string   `json:"targetKind"`
	TargetID            string   `json:"targetId"`
	EstimatedFakeDelta  int64    `json:"estimatedFakeDelta"`
	SuspectAccountIDs   []string `json:"suspectAccountIds"`
	SuspectPeerPrefixes []string `json:"suspectPeerPrefixes"`
	Confidence          float64  `json:"confidence"`
	Reason              string   `json:"reason,omitempty"`
	Status              string   `json:"status"`
	WindowStart         string   `json:"windowStart"`
	WindowEnd           string   `json:"windowEnd"`
	DetectedAt          string   `json:"detectedAt"`
	UpdatedAt           string   `json:"updatedAt"`
	ResolvedAt          string   `json:"resolvedAt,omitempty"`
	ResolvedBy          string   `json:"resolvedBy,omitempty"`
	ResolutionNote      string   `json:"resolutionNote,omitempty"`
	RollbackApplied     bool     `json:"rollbackApplied"`
	RollbackDelta       int64    `json:"rollbackDelta,omitempty"`
	RollbackHookKind    string   `json:"rollbackHookKind,omitempty"`
}

type RollbackIncidentDTO struct {
	Incident          IncidentDTO `json:"incident"`
	Applied           bool        `json:"applied"`
	AlreadyRolledBack bool        `json:"alreadyRolledBack"`
}

type QuarantinedActorDTO struct {
	ActorKey      string  `json:"actorKey"`
	ActorKind     string  `json:"actorKind"`
	AccountID     string  `json:"accountId,omitempty"`
	RemotePeer    string  `json:"remotePeer,omitempty"`
	Reason        string  `json:"reason,omitempty"`
	IncidentID    string  `json:"incidentId,omitempty"`
	RiskScore     float64 `json:"riskScore"`
	QuarantinedAt string  `json:"quarantinedAt"`
	ExpiresAt     string  `json:"expiresAt,omitempty"`
	UpdatedAt     string  `json:"updatedAt"`
}

type CreateQuarantinedActorRequest struct {
	ActorKind       string  `json:"actorKind"`
	AccountID       string  `json:"accountId,omitempty"`
	RemotePeer      string  `json:"remotePeer,omitempty"`
	ActorKey        string  `json:"actorKey,omitempty"`
	Reason          string  `json:"reason"`
	DurationSeconds int64   `json:"durationSeconds,omitempty"`
	RiskScore       float64 `json:"riskScore,omitempty"`
}

type IncidentSummaryDTO struct {
	TotalIncidents             int64 `json:"totalIncidents"`
	DetectedCount              int64 `json:"detectedCount"`
	RolledBackCount            int64 `json:"rolledBackCount"`
	DismissedCount             int64 `json:"dismissedCount"`
	TotalEstimatedFakeDelta    int64 `json:"totalEstimatedFakeDelta"`
	DetectedEstimatedFakeDelta int64 `json:"detectedEstimatedFakeDelta"`
	TotalRolledBackDelta       int64 `json:"totalRolledBackDelta"`
	ActiveQuarantinedCount     int64 `json:"activeQuarantinedCount"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toIncidentDTO(inc api.Incident) IncidentDTO {
	accts := inc.SuspectAccountIDs
	if accts == nil {
		accts = []string{}
	}
	prefixes := inc.SuspectPeerPrefixes
	if prefixes == nil {
		prefixes = []string{}
	}
	var resolvedAt string
	if inc.ResolvedAt != nil {
		resolvedAt = formatMillis(*inc.ResolvedAt)
	}
	return IncidentDTO{
		IncidentID:          inc.IncidentID,
		Kind:                inc.Kind,
		TargetKind:          inc.TargetKind,
		TargetID:            inc.TargetID,
		EstimatedFakeDelta:  inc.EstimatedFakeDelta,
		SuspectAccountIDs:   accts,
		SuspectPeerPrefixes: prefixes,
		Confidence:          inc.Confidence,
		Reason:              inc.Reason,
		Status:              inc.Status,
		WindowStart:         formatMillis(inc.WindowStart),
		WindowEnd:           formatMillis(inc.WindowEnd),
		DetectedAt:          formatMillis(inc.DetectedAt),
		UpdatedAt:           formatMillis(inc.UpdatedAt),
		ResolvedAt:          resolvedAt,
		ResolvedBy:          inc.ResolvedBy,
		ResolutionNote:      inc.ResolutionNote,
		RollbackApplied:     inc.RollbackApplied,
		RollbackDelta:       inc.RollbackDelta,
		RollbackHookKind:    inc.RollbackHookKind,
	}
}

func toQuarantinedActorDTO(actor api.QuarantinedActor) QuarantinedActorDTO {
	var expiresAt string
	if actor.ExpiresAt != nil {
		expiresAt = formatMillis(*actor.ExpiresAt)
	}
	return QuarantinedActorDTO{
		ActorKey:      actor.ActorKey,
		ActorKind:     actor.ActorKind,
		AccountID:     actor.AccountID,
		RemotePeer:    actor.RemotePeer,
		Reason:        actor.Reason,
		IncidentID:    actor.IncidentID,
		RiskScore:     actor.RiskScore,
		QuarantinedAt: formatMillis(actor.QuarantinedAt),
		ExpiresAt:     expiresAt,
		UpdatedAt:     formatMillis(actor.UpdatedAt),
	}
}
