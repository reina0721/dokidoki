package store

import (
	"context"
	"math"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/signal"
)

const (
	maxIncidentConfidenceClamp = 0.95
	quarantinedFraudFactorCap  = 0.1
)

var (
	_ api.Store             = (*RiskStore)(nil)
	_ api.TrustSignalReader = (*RiskStore)(nil)
)

// EvaluateWorkTrust queries non-dismissed anti-fraud incidents matching (targetKind, targetID)
// within [windowStart, windowEnd] and checks whether creatorAccountID has an active quarantine
// in risk-quarantined-actors, returning the computed WorkTrustSignal.
func (s *RiskStore) EvaluateWorkTrust(
	ctx context.Context,
	targetKind, targetID, creatorAccountID string,
	windowStart, windowEnd int64,
) (api.WorkTrustSignal, error) {
	ds, err := s.store()
	if err != nil {
		return api.WorkTrustSignal{}, err
	}

	normKind := strings.ToLower(strings.TrimSpace(targetKind))
	normID := strings.TrimSpace(targetID)
	normCreator := strings.TrimSpace(creatorAccountID)

	var incidents []api.Incident
	validWindow := !(windowStart > 0 && windowEnd > 0 && windowEnd < windowStart)
	if normKind != "" && normID != "" && validWindow {
		conds := []datastore.Filter{
			datastore.Eq("targetKind", normKind),
			datastore.Eq("targetId", normID),
			datastore.Ne("status", api.IncidentStatusDismissed),
		}
		if windowStart > 0 {
			conds = append(conds, datastore.Gte("detectedAt", windowStart))
		}
		if windowEnd > 0 {
			conds = append(conds, datastore.Lte("detectedAt", windowEnd))
		}

		var docs []incidentDoc
		if findErr := ds.Collection(colIncidents).Find(ctx, datastore.And(conds...), datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Asc("detectedAt"), datastore.Asc("incidentId")},
		}, &docs); findErr != nil {
			return api.WorkTrustSignal{}, findErr
		}
		for _, doc := range docs {
			incidents = append(incidents, fromIncidentDoc(doc))
		}
	}

	var quarantined bool
	if actorKey := signal.AccountActorKey(normCreator); actorKey != "" {
		quarantined, err = s.IsAnyActorQuarantined(ctx, []string{actorKey}, s.nowMillis(0))
		if err != nil {
			return api.WorkTrustSignal{}, err
		}
	}

	return ComputeWorkTrustSignal(normKind, normID, normCreator, windowStart, windowEnd, incidents, quarantined), nil
}

// ComputeWorkTrustSignal deterministically folds anti-fraud incidents and creator quarantine
// state into a WorkTrustSignal over the inclusive [windowStart, windowEnd] range.
// Non-positive windowStart or windowEnd leaves that side unbounded.
func ComputeWorkTrustSignal(
	targetKind, targetID, creatorAccountID string,
	windowStart, windowEnd int64,
	incidents []api.Incident,
	creatorQuarantined bool,
) api.WorkTrustSignal {
	normKind := strings.ToLower(strings.TrimSpace(targetKind))
	normID := strings.TrimSpace(targetID)
	normCreator := strings.TrimSpace(creatorAccountID)

	fraudFactor := 1.0
	var estimatedFakeViews int64
	var incidentCount int

	if normKind != "" && normID != "" {
		for _, inc := range incidents {
			if strings.EqualFold(strings.TrimSpace(inc.Status), api.IncidentStatusDismissed) {
				continue
			}
			if !strings.EqualFold(strings.TrimSpace(inc.TargetKind), normKind) ||
				strings.TrimSpace(inc.TargetID) != normID {
				continue
			}
			if !incidentWithinWindow(inc, windowStart, windowEnd) {
				continue
			}

			incidentCount++
			if strings.EqualFold(strings.TrimSpace(inc.Kind), api.IncidentKindFakeViews) && inc.EstimatedFakeDelta > 0 {
				estimatedFakeViews += inc.EstimatedFakeDelta
			}
			conf := clampFloat(inc.Confidence, 0.0, maxIncidentConfidenceClamp)
			fraudFactor *= 1.0 - conf
		}
	}

	if creatorQuarantined && fraudFactor > quarantinedFraudFactorCap {
		fraudFactor = quarantinedFraudFactorCap
	}
	fraudFactor = clampFloat(fraudFactor, 0.0, 1.0)

	return api.WorkTrustSignal{
		TargetKind:         normKind,
		TargetID:           normID,
		CreatorAccountID:   normCreator,
		FraudFactor:        fraudFactor,
		EstimatedFakeViews: estimatedFakeViews,
		CreatorQuarantined: creatorQuarantined,
		IncidentCount:      incidentCount,
	}
}

// IsQuarantineActive reports whether actor is actively quarantined at nowMillis.
// Nil ExpiresAt represents an indefinite quarantine; non-nil ExpiresAt is active
// strictly while *ExpiresAt > nowMillis.
func IsQuarantineActive(actor api.QuarantinedActor, nowMillis int64) bool {
	if actor.ExpiresAt == nil {
		return true
	}
	return *actor.ExpiresAt > nowMillis
}

// HasActiveAccountQuarantine reports whether any quarantine entry for accountID
// is active at nowMillis.
func HasActiveAccountQuarantine(actors []api.QuarantinedActor, accountID string, nowMillis int64) bool {
	key := signal.AccountActorKey(accountID)
	if key == "" {
		return false
	}
	normAccount := strings.TrimSpace(accountID)
	for _, actor := range actors {
		matchesKey := strings.TrimSpace(actor.ActorKey) == key
		matchesAccount := strings.EqualFold(strings.TrimSpace(actor.ActorKind), api.ActorKindAccount) &&
			strings.TrimSpace(actor.AccountID) == normAccount
		if (matchesKey || matchesAccount) && IsQuarantineActive(actor, nowMillis) {
			return true
		}
	}
	return false
}

func incidentWithinWindow(inc api.Incident, windowStart, windowEnd int64) bool {
	if windowStart <= 0 && windowEnd <= 0 {
		return true
	}
	if windowStart > 0 && windowEnd > 0 && windowEnd < windowStart {
		return false
	}
	ts := inc.DetectedAt
	if ts <= 0 {
		ts = inc.WindowEnd
	}
	if windowStart > 0 && ts < windowStart {
		return false
	}
	if windowEnd > 0 && ts > windowEnd {
		return false
	}
	return true
}

func clampFloat(v, minVal, maxVal float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, -1) || v < minVal {
		return minVal
	}
	if math.IsInf(v, 1) || v > maxVal {
		return maxVal
	}
	return v
}
