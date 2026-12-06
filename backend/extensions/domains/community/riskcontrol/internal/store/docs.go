package store

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
)

type telemetryEventDoc struct {
	EventID        string    `bson:"eventId"`
	Kind           string    `bson:"kind"`
	TargetKind     string    `bson:"targetKind,omitempty"`
	TargetID       string    `bson:"targetId,omitempty"`
	ActorAccountID string    `bson:"actorAccountId,omitempty"`
	RemotePeer     string    `bson:"remotePeer,omitempty"`
	PeerPrefix     string    `bson:"peerPrefix,omitempty"`
	UserAgent      string    `bson:"userAgent,omitempty"`
	UAFingerprint  string    `bson:"uaFingerprint,omitempty"`
	SessionID      string    `bson:"sessionId,omitempty"`
	OccurredAt     int64     `bson:"occurredAt"`
	ExpiresAt      int64     `bson:"expiresAt"`
	ExpiresAtDate  time.Time `bson:"expiresAtDate"`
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
	IncidentID          string   `bson:"incidentId"`
	DedupeKey           string   `bson:"dedupeKey,omitempty"`
	Kind                string   `bson:"kind"`
	TargetKind          string   `bson:"targetKind"`
	TargetID            string   `bson:"targetId"`
	EstimatedFakeDelta  int64    `bson:"estimatedFakeDelta"`
	SuspectAccountIDs   []string `bson:"suspectAccountIds"`
	SuspectPeerPrefixes []string `bson:"suspectPeerPrefixes"`
	Confidence          float64  `bson:"confidence"`
	Reason              string   `bson:"reason,omitempty"`
	Status              string   `bson:"status"`
	WindowStart         int64    `bson:"windowStart"`
	WindowEnd           int64    `bson:"windowEnd"`
	DetectedAt          int64    `bson:"detectedAt"`
	UpdatedAt           int64    `bson:"updatedAt"`
	ResolvedAt          *int64   `bson:"resolvedAt,omitempty"`
	ResolvedBy          string   `bson:"resolvedBy,omitempty"`
	ResolutionNote      string   `bson:"resolutionNote,omitempty"`
	RollbackClaimed     bool     `bson:"rollbackClaimed"`
	RollbackApplied     bool     `bson:"rollbackApplied"`
	RollbackDelta       int64    `bson:"rollbackDelta,omitempty"`
	RollbackHookKind    string   `bson:"rollbackHookKind,omitempty"`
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
	ActorKey      string  `bson:"actorKey"`
	ActorKind     string  `bson:"actorKind"`
	AccountID     string  `bson:"accountId,omitempty"`
	RemotePeer    string  `bson:"remotePeer,omitempty"`
	Reason        string  `bson:"reason,omitempty"`
	IncidentID    string  `bson:"incidentId,omitempty"`
	RiskScore     float64 `bson:"riskScore"`
	QuarantinedAt int64   `bson:"quarantinedAt"`
	ExpiresAt     *int64  `bson:"expiresAt,omitempty"`
	UpdatedAt     int64   `bson:"updatedAt"`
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
