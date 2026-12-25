package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
)

// SummarizeIncidents computes server-wide counts and anomaly delta totals across all incidents and active quarantines.
func (s *RiskStore) SummarizeIncidents(ctx context.Context, nowMillis int64) (api.IncidentSummary, error) {
	ds, err := s.store()
	if err != nil {
		return api.IncidentSummary{}, err
	}
	now := s.nowMillis(nowMillis)
	var docs []incidentDoc
	if err := ds.Collection(colIncidents).Find(ctx, datastore.All(), datastore.FindOptions{
		Projection: []string{"status", "estimatedFakeDelta", "rollbackDelta"},
	}, &docs); err != nil {
		return api.IncidentSummary{}, err
	}
	var sum api.IncidentSummary
	sum.TotalIncidents = int64(len(docs))
	for _, d := range docs {
		sum.TotalEstimatedFakeDelta += d.EstimatedFakeDelta
		sum.TotalRolledBackDelta += d.RollbackDelta
		switch d.Status {
		case api.IncidentStatusDetected:
			sum.DetectedCount++
			sum.DetectedEstimatedFakeDelta += d.EstimatedFakeDelta
		case api.IncidentStatusRolledBack:
			sum.RolledBackCount++
		case api.IncidentStatusDismissed:
			sum.DismissedCount++
		}
	}
	activeQ, err := ds.Collection(colQuarantinedActors).Count(ctx, datastore.Or(
		datastore.Eq("expiresAt", nil),
		datastore.Exists("expiresAt", false),
		datastore.Gt("expiresAt", now),
	))
	if err != nil {
		return api.IncidentSummary{}, err
	}
	sum.ActiveQuarantinedCount = activeQ
	return sum, nil
}
