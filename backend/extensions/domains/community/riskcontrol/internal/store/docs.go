package store

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
)

type telemetryEventDoc struct {
	EventID        string    `store:"eventId"`
	Kind           string    `store:"kind"`
	TargetKind     string    `store:"targetKind,omitempty"`
	TargetID       string    `store:"targetId,omitempty"`
	ActorAccountID string    `store:"actorAccountId,omitempty"`
	RemotePeer     string    `store:"remotePeer,omitempty"`
	PeerPrefix     string    `store:"peerPrefix,omitempty"`
	UserAgent      string    `store:"userAgent,omitempty"`
	UAFingerprint  string    `store:"uaFingerprint,omitempty"`
	SessionID      string    `store:"sessionId,omitempty"`
	OccurredAt     int64     `store:"occurredAt"`
	ExpiresAt      int64     `store:"expiresAt"`
	ExpiresAtDate  time.Time `store:"expiresAtDate"`
}

func toTelemetryEventDoc(ev api.TelemetryEvent) telemetryEventDoc {
	return telemetryEventDoc{
		EventID:        ev.EventID,
		Kind:           ev.Kind,
		TargetKind:     ev.TargetKind,
		TargetID:       ev.TargetID,
		ActorAccountID: ev.ActorAccountID,
		RemotePeer:     ev.RemotePeer,
		PeerPrefix:     ev.PeerPrefix,
		UserAgent:      ev.UserAgent,
		UAFingerprint:  ev.UAFingerprint,
		SessionID:      ev.SessionID,
		OccurredAt:     ev.OccurredAt,
		ExpiresAt:      ev.ExpiresAt,
		ExpiresAtDate:  time.UnixMilli(ev.ExpiresAt).UTC(),
	}
}

func fromTelemetryEventDoc(d telemetryEventDoc) api.TelemetryEvent {
	return api.TelemetryEvent{
		EventID:        d.EventID,
		Kind:           d.Kind,
		TargetKind:     d.TargetKind,
		TargetID:       d.TargetID,
		ActorAccountID: d.ActorAccountID,
		RemotePeer:     d.RemotePeer,
		PeerPrefix:     d.PeerPrefix,
		UserAgent:      d.UserAgent,
		UAFingerprint:  d.UAFingerprint,
		SessionID:      d.SessionID,
		OccurredAt:     d.OccurredAt,
		ExpiresAt:      d.ExpiresAt,
	}
}

type incidentDoc struct {
	IncidentID          string   `store:"incidentId"`
	DedupeKey           string   `store:"dedupeKey,omitempty"`
	Kind                string   `store:"kind"`
	TargetKind          string   `store:"targetKind"`
	TargetID            string   `store:"targetId"`
	EstimatedFakeDelta  int64    `store:"estimatedFakeDelta"`
	SuspectAccountIDs   []string `store:"suspectAccountIds"`
	SuspectPeerPrefixes []string `store:"suspectPeerPrefixes"`
	Confidence          float64  `store:"confidence"`
	Reason              string   `store:"reason,omitempty"`
	Status              string   `store:"status"`
	WindowStart         int64    `store:"windowStart"`
	WindowEnd           int64    `store:"windowEnd"`
	DetectedAt          int64    `store:"detectedAt"`
	UpdatedAt           int64    `store:"updatedAt"`
	ResolvedAt          *int64   `store:"resolvedAt,omitempty"`
	ResolvedBy          string   `store:"resolvedBy,omitempty"`
	ResolutionNote      string   `store:"resolutionNote,omitempty"`
	RollbackClaimed     bool     `store:"rollbackClaimed"`
	RollbackApplied     bool     `store:"rollbackApplied"`
	RollbackDelta       int64    `store:"rollbackDelta,omitempty"`
	RollbackHookKind    string   `store:"rollbackHookKind,omitempty"`
}

func toIncidentDoc(inc api.Incident) incidentDoc {
	accts := inc.SuspectAccountIDs
	if accts == nil {
		accts = []string{}
	}
	prefixes := inc.SuspectPeerPrefixes
	if prefixes == nil {
		prefixes = []string{}
	}
	return incidentDoc{
		IncidentID:          inc.IncidentID,
		DedupeKey:           inc.DedupeKey,
		Kind:                inc.Kind,
		TargetKind:          inc.TargetKind,
		TargetID:            inc.TargetID,
		EstimatedFakeDelta:  inc.EstimatedFakeDelta,
		SuspectAccountIDs:   accts,
		SuspectPeerPrefixes: prefixes,
		Confidence:          inc.Confidence,
		Reason:              inc.Reason,
		Status:              inc.Status,
		WindowStart:         inc.WindowStart,
		WindowEnd:           inc.WindowEnd,
		DetectedAt:          inc.DetectedAt,
		UpdatedAt:           inc.UpdatedAt,
		ResolvedAt:          inc.ResolvedAt,
		ResolvedBy:          inc.ResolvedBy,
		ResolutionNote:      inc.ResolutionNote,
		RollbackApplied:     inc.RollbackApplied,
		RollbackDelta:       inc.RollbackDelta,
		RollbackHookKind:    inc.RollbackHookKind,
	}
}

func fromIncidentDoc(d incidentDoc) api.Incident {
	accts := d.SuspectAccountIDs
	if accts == nil {
		accts = []string{}
	}
	prefixes := d.SuspectPeerPrefixes
	if prefixes == nil {
		prefixes = []string{}
	}
	return api.Incident{
		IncidentID:          d.IncidentID,
		DedupeKey:           d.DedupeKey,
		Kind:                d.Kind,
		TargetKind:          d.TargetKind,
		TargetID:            d.TargetID,
		EstimatedFakeDelta:  d.EstimatedFakeDelta,
		SuspectAccountIDs:   accts,
		SuspectPeerPrefixes: prefixes,
		Confidence:          d.Confidence,
		Reason:              d.Reason,
		Status:              d.Status,
		WindowStart:         d.WindowStart,
		WindowEnd:           d.WindowEnd,
		DetectedAt:          d.DetectedAt,
		UpdatedAt:           d.UpdatedAt,
		ResolvedAt:          d.ResolvedAt,
		ResolvedBy:          d.ResolvedBy,
		ResolutionNote:      d.ResolutionNote,
		RollbackApplied:     d.RollbackApplied,
		RollbackDelta:       d.RollbackDelta,
		RollbackHookKind:    d.RollbackHookKind,
	}
}

type quarantinedActorDoc struct {
	ActorKey      string  `store:"actorKey"`
	ActorKind     string  `store:"actorKind"`
	AccountID     string  `store:"accountId,omitempty"`
	RemotePeer    string  `store:"remotePeer,omitempty"`
	Reason        string  `store:"reason,omitempty"`
	IncidentID    string  `store:"incidentId,omitempty"`
	RiskScore     float64 `store:"riskScore"`
	QuarantinedAt int64   `store:"quarantinedAt"`
	ExpiresAt     *int64  `store:"expiresAt,omitempty"`
	UpdatedAt     int64   `store:"updatedAt"`
}

func fromQuarantinedActorDoc(d quarantinedActorDoc) api.QuarantinedActor {
	return api.QuarantinedActor{
		ActorKey:      d.ActorKey,
		ActorKind:     d.ActorKind,
		AccountID:     d.AccountID,
		RemotePeer:    d.RemotePeer,
		Reason:        d.Reason,
		IncidentID:    d.IncidentID,
		RiskScore:     d.RiskScore,
		QuarantinedAt: d.QuarantinedAt,
		ExpiresAt:     d.ExpiresAt,
		UpdatedAt:     d.UpdatedAt,
	}
}
