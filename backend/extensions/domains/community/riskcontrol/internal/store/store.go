package store

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const defaultTelemetryTTL = 14 * 24 * time.Hour

// RiskStore implements api.Store over the three private collections owned by domains.riskcontrol.
type RiskStore struct {
	DB     docconn.Connection
	Tx     transaction.Transactor
	Clock  clock.Source
	Random io.Reader
}

func (s *RiskStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, api.ErrStorageUnavailable
	}
	return db, nil
}

func (s *RiskStore) primaryCol(db *mongo.Database, name string) *mongo.Collection {
	return db.Collection(name, options.Collection().SetReadPreference(readpref.Primary()))
}

func (s *RiskStore) readCol(db *mongo.Database, name string) *mongo.Collection {
	return db.Collection(name, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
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
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colTelemetryEvents).InsertMany(ctx, docs); err != nil {
		return nil, err
	}
	return ids, nil
}

// ListTelemetryEvents loads risk telemetry events inside [sinceMillis, untilMillis] in chronological order.
func (s *RiskStore) ListTelemetryEvents(ctx context.Context, sinceMillis, untilMillis int64, limit int) ([]api.TelemetryEvent, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50000
	}
	filter := bson.D{
		{Key: "occurredAt", Value: bson.D{
			{Key: "$gte", Value: sinceMillis},
			{Key: "$lte", Value: untilMillis},
		}},
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "occurredAt", Value: 1}}).
		SetLimit(int64(limit))
	cur, err := s.readCol(db, colTelemetryEvents).Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Telemetry cursor is completely drained or abandoned on function exit.
	}()

	var out []api.TelemetryEvent
	for cur.Next(ctx) {
		var doc telemetryEventDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, fromTelemetryEventDoc(doc))
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// UpsertDetectedIncident inserts a new detected incident or refreshes an open incident with the same dedupeKey.
func (s *RiskStore) UpsertDetectedIncident(ctx context.Context, inc api.Incident) (api.Incident, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.Incident{}, false, err
	}
	col := s.primaryCol(db, colIncidents)
	now := s.nowMillis(inc.DetectedAt)

	if dedupe := strings.TrimSpace(inc.DedupeKey); dedupe != "" {
		var existing incidentDoc
		findErr := col.FindOne(ctx, bson.D{{Key: "dedupeKey", Value: dedupe}}).Decode(&existing)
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
				bson.D{
					{Key: "incidentId", Value: existing.IncidentID},
					{Key: "status", Value: api.IncidentStatusDetected},
				},
				bson.D{{Key: "$set", Value: bson.D{
					{Key: "estimatedFakeDelta", Value: inc.EstimatedFakeDelta},
					{Key: "suspectAccountIds", Value: accts},
					{Key: "suspectPeerPrefixes", Value: prefixes},
					{Key: "confidence", Value: inc.Confidence},
					{Key: "reason", Value: inc.Reason},
					{Key: "windowEnd", Value: inc.WindowEnd},
					{Key: "updatedAt", Value: now},
				}}},
				options.FindOneAndUpdate().SetReturnDocument(options.After),
			).Decode(&updated)
			if err != nil {
				if errors.Is(err, mongo.ErrNoDocuments) {
					return fromIncidentDoc(existing), false, nil
				}
				return api.Incident{}, false, err
			}
			return fromIncidentDoc(updated), false, nil
		case !errors.Is(findErr, mongo.ErrNoDocuments):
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
	if _, err := col.InsertOne(ctx, doc); err != nil {
		return api.Incident{}, false, err
	}
	return fromIncidentDoc(doc), true, nil
}

// GetIncident loads one anti-fraud incident by incidentId.
func (s *RiskStore) GetIncident(ctx context.Context, incidentID string) (api.Incident, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.Incident{}, false, err
	}
	var doc incidentDoc
	err = s.primaryCol(db, colIncidents).FindOne(ctx, bson.D{{Key: "incidentId", Value: strings.TrimSpace(incidentID)}}).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Incident{}, false, nil
		}
		return api.Incident{}, false, err
	}
	return fromIncidentDoc(doc), true, nil
}

// ListIncidents returns a paginated slice of anti-fraud incidents filtered by optional status and kind.
func (s *RiskStore) ListIncidents(ctx context.Context, filter api.IncidentFilter) ([]api.Incident, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(filter.Page, filter.PageSize)
	q := bson.D{}
	if st := strings.TrimSpace(filter.Status); st != "" {
		q = append(q, bson.E{Key: "status", Value: st})
	}
	if k := strings.TrimSpace(filter.Kind); k != "" {
		q = append(q, bson.E{Key: "kind", Value: k})
	}
	col := s.readCol(db, colIncidents)
	total, err := col.CountDocuments(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "detectedAt", Value: -1}, {Key: "incidentId", Value: -1}}).
		SetSkip(int64(page-1) * int64(pageSize)).
		SetLimit(int64(pageSize))
	cur, err := col.Find(ctx, q, opts)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Incident list cursor is drained or aborted before returning.
	}()

	items := make([]api.Incident, 0, pageSize)
	for cur.Next(ctx) {
		var doc incidentDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, 0, err
		}
		items = append(items, fromIncidentDoc(doc))
	}
	if err := cur.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ClaimIncidentRollback atomically acquires the execution lock for rolling back an incident.
// When the incident is already rolled_back, it returns alreadyRolledBack=true for idempotency.
func (s *RiskStore) ClaimIncidentRollback(ctx context.Context, incidentID string, nowMillis int64) (api.Incident, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.Incident{}, false, err
	}
	col := s.primaryCol(db, colIncidents)
	id := strings.TrimSpace(incidentID)
	now := s.nowMillis(nowMillis)

	var claimed incidentDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.D{
			{Key: "incidentId", Value: id},
			{Key: "status", Value: api.IncidentStatusDetected},
			{Key: "rollbackClaimed", Value: bson.D{{Key: "$ne", Value: true}}},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "rollbackClaimed", Value: true},
			{Key: "updatedAt", Value: now},
		}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&claimed)
	if err == nil {
		return fromIncidentDoc(claimed), false, nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return api.Incident{}, false, err
	}

	var existing incidentDoc
	if findErr := col.FindOne(ctx, bson.D{{Key: "incidentId", Value: id}}).Decode(&existing); findErr != nil {
		if errors.Is(findErr, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.Incident{}, err
	}
	now := s.nowMillis(nowMillis)
	var updated incidentDoc
	err = s.primaryCol(db, colIncidents).FindOneAndUpdate(
		ctx,
		bson.D{{Key: "incidentId", Value: strings.TrimSpace(incidentID)}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: api.IncidentStatusRolledBack},
			{Key: "rollbackClaimed", Value: false},
			{Key: "rollbackApplied", Value: true},
			{Key: "rollbackDelta", Value: delta},
			{Key: "rollbackHookKind", Value: hookKind},
			{Key: "resolvedAt", Value: now},
			{Key: "resolvedBy", Value: actorID},
			{Key: "resolutionNote", Value: note},
			{Key: "updatedAt", Value: now},
		}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Incident{}, api.ErrNotFound
		}
		return api.Incident{}, err
	}
	return fromIncidentDoc(updated), nil
}

// ReleaseIncidentRollbackClaim clears an in-flight rollback claim when the external hook fails.
func (s *RiskStore) ReleaseIncidentRollbackClaim(ctx context.Context, incidentID string, nowMillis int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = s.primaryCol(db, colIncidents).UpdateOne(
		ctx,
		bson.D{
			{Key: "incidentId", Value: strings.TrimSpace(incidentID)},
			{Key: "status", Value: api.IncidentStatusDetected},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "rollbackClaimed", Value: false},
			{Key: "updatedAt", Value: s.nowMillis(nowMillis)},
		}}},
	)
	return err
}

// DismissIncident transitions a detected anti-fraud incident to dismissed.
func (s *RiskStore) DismissIncident(ctx context.Context, incidentID, actorID, note string, nowMillis int64) (api.Incident, error) {
	db, err := s.database()
	if err != nil {
		return api.Incident{}, err
	}
	col := s.primaryCol(db, colIncidents)
	id := strings.TrimSpace(incidentID)
	now := s.nowMillis(nowMillis)

	var updated incidentDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.D{
			{Key: "incidentId", Value: id},
			{Key: "status", Value: api.IncidentStatusDetected},
			{Key: "rollbackClaimed", Value: bson.D{{Key: "$ne", Value: true}}},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: api.IncidentStatusDismissed},
			{Key: "resolvedAt", Value: now},
			{Key: "resolvedBy", Value: actorID},
			{Key: "resolutionNote", Value: note},
			{Key: "updatedAt", Value: now},
		}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err == nil {
		return fromIncidentDoc(updated), nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return api.Incident{}, err
	}

	var existing incidentDoc
	if findErr := col.FindOne(ctx, bson.D{{Key: "incidentId", Value: id}}).Decode(&existing); findErr != nil {
		if errors.Is(findErr, mongo.ErrNoDocuments) {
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
	db, err := s.database()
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
	setFields := bson.D{
		{Key: "actorKind", Value: actor.ActorKind},
		{Key: "accountId", Value: actor.AccountID},
		{Key: "remotePeer", Value: actor.RemotePeer},
		{Key: "reason", Value: actor.Reason},
		{Key: "incidentId", Value: actor.IncidentID},
		{Key: "riskScore", Value: actor.RiskScore},
		{Key: "updatedAt", Value: now},
	}
	if actor.ExpiresAt != nil {
		setFields = append(setFields, bson.E{Key: "expiresAt", Value: *actor.ExpiresAt})
	} else {
		setFields = append(setFields, bson.E{Key: "expiresAt", Value: nil})
	}

	var doc quarantinedActorDoc
	err = s.primaryCol(db, colQuarantinedActors).FindOneAndUpdate(
		ctx,
		bson.D{{Key: "actorKey", Value: key}},
		bson.D{
			{Key: "$setOnInsert", Value: bson.D{
				{Key: "actorKey", Value: key},
				{Key: "quarantinedAt", Value: qAt},
			}},
			{Key: "$set", Value: setFields},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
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
	db, err := s.database()
	if err != nil {
		return false, err
	}
	now := s.nowMillis(nowMillis)
	filter := bson.D{
		{Key: "actorKey", Value: bson.D{{Key: "$in", Value: actorKeys}}},
		{Key: "$or", Value: bson.A{
			bson.D{{Key: "expiresAt", Value: nil}},
			bson.D{{Key: "expiresAt", Value: bson.D{{Key: "$exists", Value: false}}}},
			bson.D{{Key: "expiresAt", Value: bson.D{{Key: "$gt", Value: now}}}},
		}},
	}
	count, err := s.readCol(db, colQuarantinedActors).CountDocuments(ctx, filter, options.Count().SetLimit(1))
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListQuarantinedActors returns a paginated list of quarantined actors.
func (s *RiskStore) ListQuarantinedActors(ctx context.Context, filter api.QuarantinedFilter) ([]api.QuarantinedActor, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(filter.Page, filter.PageSize)
	q := bson.D{}
	if kind := strings.TrimSpace(filter.ActorKind); kind != "" {
		q = append(q, bson.E{Key: "actorKind", Value: kind})
	}
	col := s.readCol(db, colQuarantinedActors)
	total, err := col.CountDocuments(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "quarantinedAt", Value: -1}, {Key: "actorKey", Value: 1}}).
		SetSkip(int64(page-1) * int64(pageSize)).
		SetLimit(int64(pageSize))
	cur, err := col.Find(ctx, q, opts)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Quarantined actors cursor is drained or aborted before returning.
	}()

	items := make([]api.QuarantinedActor, 0, pageSize)
	for cur.Next(ctx) {
		var doc quarantinedActorDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, 0, err
		}
		items = append(items, fromQuarantinedActorDoc(doc))
	}
	if err := cur.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// DeleteQuarantinedActor releases a quarantined actor entry by its unique actorKey.
func (s *RiskStore) DeleteQuarantinedActor(ctx context.Context, actorKey string) (bool, error) {
	db, err := s.database()
	if err != nil {
		return false, err
	}
	res, err := s.primaryCol(db, colQuarantinedActors).DeleteOne(ctx, bson.D{{Key: "actorKey", Value: strings.TrimSpace(actorKey)}})
	if err != nil {
		return false, err
	}
	return res.DeletedCount > 0, nil
}
