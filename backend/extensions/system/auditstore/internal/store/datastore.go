package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
)

const EventsCollection = "audit-events"

var errConflict = errors.New("audit fact identifier conflict")

// Schema returns the engine-agnostic datastore.schemas@1 specification for system.auditstore.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "auditstore",
		Order:    5,
		Suborder: 1,
		Collections: []datastore.CollectionSpec{
			{
				Name:       EventsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "audit_events_event_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("eventId")},
						Unique: true,
					},
					{
						Name: "audit_events_occurred_desc",
						Keys: []datastore.IndexKey{datastore.DescKey("occurredAt")},
					},
					{
						Name: "audit_events_actor_occurred_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("actorAccountId"),
							datastore.DescKey("occurredAt"),
						},
					},
					{
						Name: "audit_events_action_occurred_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("action"),
							datastore.DescKey("occurredAt"),
						},
					},
					{
						Name: "audit_events_object_occurred_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("object"),
							datastore.DescKey("occurredAt"),
						},
					},
					{
						Name: "audit_events_correlation_occurred_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("correlationId"),
							datastore.DescKey("occurredAt"),
						},
					},
					{
						Name: "audit_events_expires_asc",
						Keys: []datastore.IndexKey{datastore.AscKey("expiresAt")},
					},
				},
			},
		},
	}
}

type eventDocument struct {
	ID            string    `store:"_id" json:"_id"`
	EventID       string    `store:"eventId" json:"eventId"`
	CorrelationID string    `store:"correlationId" json:"correlationId"`
	Action        string    `store:"action" json:"action"`
	Actor         string    `store:"actorAccountId,omitempty" json:"actorAccountId,omitempty"`
	Object        string    `store:"object,omitempty" json:"object,omitempty"`
	Outcome       string    `store:"outcome" json:"outcome"`
	OccurredAt    time.Time `store:"occurredAt" json:"occurredAt"`
	ConfirmedAt   time.Time `store:"confirmedAt" json:"confirmedAt"`
	ExpiresAt     time.Time `store:"expiresAt" json:"expiresAt"`
}

func entry(f audit.Fact, days int, confirmed time.Time) eventDocument {
	at := f.OccurredAt.UTC().Truncate(time.Millisecond)
	now := confirmed.UTC().Truncate(time.Millisecond)
	return eventDocument{
		ID:            f.ID,
		EventID:       f.ID,
		CorrelationID: f.CorrelationID,
		Action:        f.Action,
		Actor:         f.Actor,
		Object:        f.Object,
		Outcome:       f.Outcome,
		OccurredAt:    at,
		ConfirmedAt:   now,
		ExpiresAt:     now.AddDate(0, 0, days),
	}
}

func (d eventDocument) same(other eventDocument) bool {
	return d.EventID == other.EventID &&
		d.CorrelationID == other.CorrelationID &&
		d.Action == other.Action &&
		d.Actor == other.Actor &&
		d.Object == other.Object &&
		d.Outcome == other.Outcome
}

func (d eventDocument) toFact() audit.Fact {
	return audit.Fact{
		ID:            d.EventID,
		CorrelationID: d.CorrelationID,
		Action:        d.Action,
		Actor:         d.Actor,
		Object:        d.Object,
		Outcome:       d.Outcome,
		OccurredAt:    d.OccurredAt.UTC(),
	}
}

type datastorePrimary struct {
	ds          datastore.Store
	days        int
	clock       clock.Source
	objects     objectstore.Store
	asyncPolicy func() quota.AsyncPolicy
}

func (p *datastorePrimary) retentionDays() int {
	if p.asyncPolicy != nil {
		if d := p.asyncPolicy().AuditHotRetentionDays; d > 0 {
			return d
		}
	}
	return p.days
}

func (p *datastorePrimary) coldArchiveEnabled() bool {
	if p.objects == nil {
		return false
	}
	if p.asyncPolicy != nil {
		return p.asyncPolicy().AuditColdArchiveEnabled
	}
	return true
}

func setupDatastore(ds datastore.Store, cfg Settings, source clock.Source) (*datastorePrimary, error) {
	if ds == nil {
		return nil, errors.New("audit datastore unavailable")
	}
	days := cfg.Days
	if days <= 0 {
		days = DefaultRetentionDays
	}
	return &datastorePrimary{ds: ds, days: days, clock: source}, nil
}

func (p *datastorePrimary) put(ctx context.Context, f audit.Fact) error {
	if p == nil || p.ds == nil {
		return errors.New("audit datastore unavailable")
	}
	doc := entry(f, p.retentionDays(), clock.Now(p.clock))
	opCtx := p.ds.DetachTx(ctx)
	col := p.ds.Collection(EventsCollection)

	err := col.InsertOne(opCtx, doc)
	if err == nil {
		return nil
	}
	if !errors.Is(err, datastore.ErrDuplicateKey) {
		return err
	}
	var found eventDocument
	if findErr := col.FindOne(opCtx, datastore.Eq("eventId", doc.EventID), datastore.FindOneOptions{}, &found); findErr != nil {
		return findErr
	}
	if !doc.same(found) {
		return errConflict
	}
	return nil
}

func (p *datastorePrimary) pruneExpired(ctx context.Context) {
	if p == nil || p.ds == nil {
		return
	}
	now := clock.Now(p.clock).UTC()
	opCtx := p.ds.DetachTx(ctx)
	col := p.ds.Collection(EventsCollection)
	if p.coldArchiveEnabled() {
		var expired []eventDocument
		if err := col.Find(opCtx, datastore.Lte("expiresAt", now), datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("expiresAt")},
			Limit: 256,
		}, &expired); err != nil || len(expired) == 0 {
			return
		}
		var rawBuf bytes.Buffer
		zw, err := zstd.NewWriter(&rawBuf)
		if err != nil {
			return
		}
		ids := make([]string, 0, len(expired))
		for _, item := range expired {
			line, mErr := json.Marshal(item)
			if mErr != nil {
				// Release zstd encoder buffer on JSON marshal abort.
				_ = zw.Close()
				return
			}
			if _, wErr := zw.Write(append(line, '\n')); wErr != nil {
				// Release zstd encoder buffer on in-memory write abort.
				_ = zw.Close()
				return
			}
			ids = append(ids, item.ID)
		}
		if err := zw.Close(); err != nil {
			return
		}
		archiveKey := fmt.Sprintf("audit-archives/%s/audit-%d-%s.jsonl.zst",
			now.Format("2006/01/02"), now.UnixMilli(), datastore.NewID())
		payload := rawBuf.Bytes()
		if _, err := p.objects.PutObject(opCtx, objectstore.PutInput{
			Key:         archiveKey,
			Body:        bytes.NewReader(payload),
			Size:        int64(len(payload)),
			ContentType: "application/zstd",
		}); err != nil {
			// Retain hot audit records until cold object storage upload succeeds.
			return
		}
		// Best-effort hot table purge after durable cold archive upload; idempotent on next sweep.
		_, _ = col.DeleteMany(opCtx, datastore.In("_id", ids))
		return
	}
	// Best-effort retention sweep; transient failures retry on the next replay ticker pass.
	_, _ = col.DeleteMany(opCtx, datastore.Lte("expiresAt", now))
}
