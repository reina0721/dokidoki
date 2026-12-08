package store

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
)

const defaultTelemetryTTL = 14 * 24 * time.Hour

// RiskStore implements api.Store over the three private collections owned by domains.riskcontrol.
type RiskStore struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

func (s *RiskStore) store() (datastore.Store, error) {
	if s.Store == nil {
		return nil, api.ErrStorageUnavailable
	}
	return s.Store, nil
}

func (s *RiskStore) nowMillis(override int64) int64 {
	if override > 0 {
		return override
	}
	return clock.Now(s.Clock).UTC().UnixMilli()
}

func (s *RiskStore) newID(now int64) (string, error) {
	ts := time.UnixMilli(s.nowMillis(now)).UTC()
	return entropy.UUIDv7At(s.Random, ts)
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

// InsertTelemetryEvents persists a batch of risk telemetry signals with TTL expiry metadata.
func (s *RiskStore) InsertTelemetryEvents(ctx context.Context, events []api.TelemetryEvent) ([]string, error) {
	if len(events) == 0 {
		return []string{}, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	now := s.nowMillis(0)
	docs := make([]any, 0, len(events))
	ids := make([]string, 0, len(events))
	for _, ev := range events {
		if ev.OccurredAt <= 0 {
			ev.OccurredAt = now
		}
		if ev.ExpiresAt <= 0 {
			ev.ExpiresAt = ev.OccurredAt + defaultTelemetryTTL.Milliseconds()
		}
		if strings.TrimSpace(ev.EventID) == "" {
			id, idErr := s.newID(ev.OccurredAt)
			if idErr != nil {
				return nil, idErr
			}
			ev.EventID = id
		}
		docs = append(docs, toTelemetryEventDoc(ev))
		ids = append(ids, ev.EventID)
	}
	if err := ds.Collection(colTelemetryEvents).InsertMany(ctx, docs, true); err != nil {
		return nil, err
	}
	return ids, nil
}

// ListTelemetryEvents loads risk telemetry events inside [sinceMillis, untilMillis] in chronological order.
func (s *RiskStore) ListTelemetryEvents(ctx context.Context, sinceMillis, untilMillis int64, limit int) ([]api.TelemetryEvent, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50000
	}
	filter := datastore.And(
		datastore.Gte("occurredAt", sinceMillis),
		datastore.Lte("occurredAt", untilMillis),
	)
	var docs []telemetryEventDoc
	if err := ds.Collection(colTelemetryEvents).Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("occurredAt")},
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	var out []api.TelemetryEvent
	for _, doc := range docs {
		out = append(out, fromTelemetryEventDoc(doc))
	}
	return out, nil
}

// UpsertDetectedIncident inserts a new detected incident or refreshes an open incident with the same dedupeKey.
func (s *RiskStore) UpsertDetectedIncident(ctx context.Context, inc api.Incident) (api.Incident, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.Incident{}, false, err
	}
	col := ds.Collection(colIncidents)
	now := s.nowMillis(inc.DetectedAt)

	if dedupe := strings.TrimSpace(inc.DedupeKey); dedupe != "" {
		var existing incidentDoc
		findErr := col.FindOne(ctx, datastore.Eq("dedupeKey", dedupe), datastore.FindOneOptions{}, &existing)
		switch {
		case findErr == nil:
			if existing.Status != api.IncidentStatusDetected {
				return fromIncidentDoc(existing), false, nil
			}
			accts := inc.SuspectAccountIDs
			if accts == nil {
				accts = []string{}
			}
			prefixes := inc.SuspectPeerPrefixes
			if prefixes == nil {
				prefixes = []string{}
			}
			var updated incidentDoc
			err = col.FindOneAndUpdate(
				ctx,
				datastore.And(
					datastore.Eq("incidentId", existing.IncidentID),
					datastore.Eq("status", api.IncidentStatusDetected),
				),
				datastore.NewMutation().
					Set("estimatedFakeDelta", inc.EstimatedFakeDelta).
					Set("suspectAccountIds", accts).
					Set("suspectPeerPrefixes", prefixes).
					Set("confidence", inc.Confidence).
					Set("reason", inc.Reason).
					Set("windowEnd", inc.WindowEnd).
					Set("updatedAt", now),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updated,
			)
			if err != nil {
				if errors.Is(err, datastore.ErrNotFound) {
					return fromIncidentDoc(existing), false, nil
				}
				return api.Incident{}, false, err
			}
			return fromIncidentDoc(updated), false, nil
		case !errors.Is(findErr, datastore.ErrNotFound):
			return api.Incident{}, false, findErr
		}
	}

	if strings.TrimSpace(inc.IncidentID) == "" {
		id, idErr := s.newID(now)
		if idErr != nil {
			return api.Incident{}, false, idErr
		}
		inc.IncidentID = id
	}
	if inc.Status == "" {
		inc.Status = api.IncidentStatusDetected
	}
	if inc.DetectedAt <= 0 {
		inc.DetectedAt = now
	}
	inc.UpdatedAt = now
	doc := toIncidentDoc(inc)
	if err := col.InsertOne(ctx, doc); err != nil {
		return api.Incident{}, false, err
	}
	return fromIncidentDoc(doc), true, nil
}

// GetIncident loads one anti-fraud incident by incidentId.
func (s *RiskStore) GetIncident(ctx context.Context, incidentID string) (api.Incident, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.Incident{}, false, err
	}
	var doc incidentDoc
	err = ds.Collection(colIncidents).FindOne(ctx, datastore.Eq("incidentId", strings.TrimSpace(incidentID)), datastore.FindOneOptions{}, &doc)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Incident{}, false, nil
		}
		return api.Incident{}, false, err
	}
	return fromIncidentDoc(doc), true, nil
}

// ListIncidents returns a paginated slice of anti-fraud incidents filtered by optional status and kind.
func (s *RiskStore) ListIncidents(ctx context.Context, filter api.IncidentFilter) ([]api.Incident, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(filter.Page, filter.PageSize)
	var conds []datastore.Filter
	if st := strings.TrimSpace(filter.Status); st != "" {
		conds = append(conds, datastore.Eq("status", st))
	}
	if k := strings.TrimSpace(filter.Kind); k != "" {
		conds = append(conds, datastore.Eq("kind", k))
	}
	q := datastore.And(conds...)
	col := ds.Collection(colIncidents)
	total, err := col.Count(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	var docs []incidentDoc
	if err := col.Find(ctx, q, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("detectedAt"), datastore.Desc("incidentId")},
		Skip:  int64(page-1) * int64(pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}

	items := make([]api.Incident, 0, len(docs))
	for _, doc := range docs {
		items = append(items, fromIncidentDoc(doc))
	}
	return items, total, nil
}

// ClaimIncidentRollback atomically acquires the execution lock for rolling back an incident.
// When the incident is already rolled_back, it returns alreadyRolledBack=true for idempotency.
func (s *RiskStore) ClaimIncidentRollback(ctx context.Context, incidentID string, nowMillis int64) (api.Incident, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.Incident{}, false, err
	}
	col := ds.Collection(colIncidents)
	id := strings.TrimSpace(incidentID)
	now := s.nowMillis(nowMillis)

	var claimed incidentDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("incidentId", id),
			datastore.Eq("status", api.IncidentStatusDetected),
			datastore.Ne("rollbackClaimed", true),
		),
		datastore.NewMutation().
			Set("rollbackClaimed", true).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&claimed,
	)
	if err == nil {
		return fromIncidentDoc(claimed), false, nil
	}
	if !errors.Is(err, datastore.ErrNotFound) {
		return api.Incident{}, false, err
	}

	var existing incidentDoc
	if findErr := col.FindOne(ctx, datastore.Eq("incidentId", id), datastore.FindOneOptions{}, &existing); findErr != nil {
		if errors.Is(findErr, datastore.ErrNotFound) {
			return api.Incident{}, false, api.ErrNotFound
		}
		return api.Incident{}, false, findErr
	}
	if existing.Status == api.IncidentStatusRolledBack && existing.RollbackApplied {
		return fromIncidentDoc(existing), true, nil
	}
	if existing.RollbackClaimed {
		return api.Incident{}, false, api.ErrConflict
	}
	return api.Incident{}, false, api.ErrInvalidState
}

// CompleteIncidentRollback finalizes a claimed incident rollback into status rolled_back.
func (s *RiskStore) CompleteIncidentRollback(ctx context.Context, incidentID string, delta int64, hookKind, actorID, note string, nowMillis int64) (api.Incident, error) {
	ds, err := s.store()
	if err != nil {
		return api.Incident{}, err
	}
	now := s.nowMillis(nowMillis)
	var updated incidentDoc
	err = ds.Collection(colIncidents).FindOneAndUpdate(
		ctx,
		datastore.Eq("incidentId", strings.TrimSpace(incidentID)),
		datastore.NewMutation().
			Set("status", api.IncidentStatusRolledBack).
			Set("rollbackClaimed", false).
			Set("rollbackApplied", true).
			Set("rollbackDelta", delta).
			Set("rollbackHookKind", hookKind).
			Set("resolvedAt", now).
			Set("resolvedBy", actorID).
			Set("resolutionNote", note).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Incident{}, api.ErrNotFound
		}
		return api.Incident{}, err
	}
	return fromIncidentDoc(updated), nil
}

// ReleaseIncidentRollbackClaim clears an in-flight rollback claim when the external hook fails.
func (s *RiskStore) ReleaseIncidentRollbackClaim(ctx context.Context, incidentID string, nowMillis int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	_, err = ds.Collection(colIncidents).UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("incidentId", strings.TrimSpace(incidentID)),
			datastore.Eq("status", api.IncidentStatusDetected),
		),
		datastore.NewMutation().
			Set("rollbackClaimed", false).
			Set("updatedAt", s.nowMillis(nowMillis)),
		false,
	)
	return err
}

// DismissIncident transitions a detected anti-fraud incident to dismissed.
func (s *RiskStore) DismissIncident(ctx context.Context, incidentID, actorID, note string, nowMillis int64) (api.Incident, error) {
	ds, err := s.store()
	if err != nil {
		return api.Incident{}, err
	}
	col := ds.Collection(colIncidents)
	id := strings.TrimSpace(incidentID)
	now := s.nowMillis(nowMillis)

	var updated incidentDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("incidentId", id),
			datastore.Eq("status", api.IncidentStatusDetected),
			datastore.Ne("rollbackClaimed", true),
		),
		datastore.NewMutation().
			Set("status", api.IncidentStatusDismissed).
			Set("resolvedAt", now).
			Set("resolvedBy", actorID).
			Set("resolutionNote", note).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if err == nil {
		return fromIncidentDoc(updated), nil
	}
	if !errors.Is(err, datastore.ErrNotFound) {
		return api.Incident{}, err
	}

	var existing incidentDoc
	if findErr := col.FindOne(ctx, datastore.Eq("incidentId", id), datastore.FindOneOptions{}, &existing); findErr != nil {
		if errors.Is(findErr, datastore.ErrNotFound) {
			return api.Incident{}, api.ErrNotFound
		}
		return api.Incident{}, findErr
	}
	if existing.RollbackClaimed {
		return api.Incident{}, api.ErrConflict
	}
	return api.Incident{}, api.ErrInvalidState
}

// UpsertQuarantinedActor creates or refreshes a quarantined actor entry keyed by unique actorKey.
func (s *RiskStore) UpsertQuarantinedActor(ctx context.Context, actor api.QuarantinedActor) (api.QuarantinedActor, error) {
	ds, err := s.store()
	if err != nil {
		return api.QuarantinedActor{}, err
	}
	key := strings.TrimSpace(actor.ActorKey)
	if key == "" {
		return api.QuarantinedActor{}, api.ErrInvalidInput
	}
	now := s.nowMillis(actor.UpdatedAt)
	qAt := actor.QuarantinedAt
	if qAt <= 0 {
		qAt = now
	}
	mut := datastore.NewMutation().
		SetOnInsert("actorKey", key).
		SetOnInsert("quarantinedAt", qAt).
		Set("actorKind", actor.ActorKind).
		Set("accountId", actor.AccountID).
		Set("remotePeer", actor.RemotePeer).
		Set("reason", actor.Reason).
		Set("incidentId", actor.IncidentID).
		Set("riskScore", actor.RiskScore).
		Set("updatedAt", now)
	if actor.ExpiresAt != nil {
		mut = mut.Set("expiresAt", *actor.ExpiresAt)
	} else {
		mut = mut.Set("expiresAt", nil)
	}

	var doc quarantinedActorDoc
	err = ds.Collection(colQuarantinedActors).FindOneAndUpdate(
		ctx,
		datastore.Eq("actorKey", key),
		mut,
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&doc,
	)
	if err != nil {
		return api.QuarantinedActor{}, err
	}
	return fromQuarantinedActorDoc(doc), nil
}

// IsAnyActorQuarantined reports whether any of actorKeys has an active (unexpired) quarantine record.
func (s *RiskStore) IsAnyActorQuarantined(ctx context.Context, actorKeys []string, nowMillis int64) (bool, error) {
	if len(actorKeys) == 0 {
		return false, nil
	}
	ds, err := s.store()
	if err != nil {
		return false, err
	}
	now := s.nowMillis(nowMillis)
	filter := datastore.And(
		datastore.In("actorKey", actorKeys),
		datastore.Or(
			datastore.Eq("expiresAt", nil),
			datastore.Exists("expiresAt", false),
			datastore.Gt("expiresAt", now),
		),
	)
	count, err := ds.Collection(colQuarantinedActors).Count(ctx, filter)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListQuarantinedActors returns a paginated list of quarantined actors.
func (s *RiskStore) ListQuarantinedActors(ctx context.Context, filter api.QuarantinedFilter) ([]api.QuarantinedActor, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(filter.Page, filter.PageSize)
	q := datastore.All()
	if kind := strings.TrimSpace(filter.ActorKind); kind != "" {
		q = datastore.Eq("actorKind", kind)
	}
	col := ds.Collection(colQuarantinedActors)
	total, err := col.Count(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	var docs []quarantinedActorDoc
	if err := col.Find(ctx, q, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("quarantinedAt"), datastore.Asc("actorKey")},
		Skip:  int64(page-1) * int64(pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}

	items := make([]api.QuarantinedActor, 0, len(docs))
	for _, doc := range docs {
		items = append(items, fromQuarantinedActorDoc(doc))
	}
	return items, total, nil
}

// DeleteQuarantinedActor releases a quarantined actor entry by its unique actorKey.
func (s *RiskStore) DeleteQuarantinedActor(ctx context.Context, actorKey string) (bool, error) {
	ds, err := s.store()
	if err != nil {
		return false, err
	}
	deleted, err := ds.Collection(colQuarantinedActors).DeleteOne(ctx, datastore.Eq("actorKey", strings.TrimSpace(actorKey)))
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}
