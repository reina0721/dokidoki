package relay

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	eventbusport "github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
)

const (
	defaultOutboxPageSize = 20
	maxOutboxPageSize     = 100
	maxOutboxReplayLimit  = 200
)

func toPublicOutboxRecord(rec outboxRecord) eventbusport.OutboxRecord {
	return eventbusport.OutboxRecord{
		ID:            rec.recordID(),
		Topic:         rec.Topic,
		AggregateKey:  rec.AggregateKey,
		Producer:      rec.Producer,
		Status:        rec.Status,
		Attempts:      rec.Attempts,
		NextAttemptAt: rec.NextAttemptAt,
		CreatedAt:     rec.CreatedAt,
		DeliveredAt:   rec.DeliveredAt,
		DeliveredSubs: slices.Clone(rec.DeliveredSubs),
		LastError:     rec.LastError,
	}
}

// ListOutbox queries persisted outbox rows across all deduplicated active physical DataStores.
func (r *Relay) ListOutbox(ctx context.Context, filter eventbusport.OutboxFilter) ([]eventbusport.OutboxRecord, int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if r.registry == nil {
		return nil, 0, errors.New("eventbus relay requires datastore.registry")
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = defaultOutboxPageSize
	}
	if pageSize > maxOutboxPageSize {
		pageSize = maxOutboxPageSize
	}

	status := strings.TrimSpace(filter.Status)
	topic := strings.TrimSpace(filter.Topic)
	producer := strings.TrimSpace(filter.Producer)

	stores := r.uniqueActiveStores()
	var total int64
	fetchLimit := int64(page * pageSize)
	if fetchLimit > 1000 {
		fetchLimit = 1000
	}

	var merged []outboxRecord
	for _, st := range stores {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		readCtx := st.DetachTx(ctx)
		col := st.Collection(OutboxCollection)

		preds := []datastoreport.Filter{st.producers}
		if status != "" {
			preds = append(preds, datastoreport.Eq("status", status))
		}
		if topic != "" {
			preds = append(preds, datastoreport.Eq("topic", topic))
		}
		if producer != "" {
			preds = append(preds, datastoreport.Eq("producer", producer))
		}
		q := datastoreport.And(preds...)

		count, err := col.Count(readCtx, q)
		if err != nil {
			return nil, 0, fmt.Errorf("count outbox on store %q: %w", st.StoreID(), err)
		}
		total += count
		if count == 0 {
			continue
		}

		var docs []outboxRecord
		if err := col.Find(readCtx, q, datastoreport.FindOptions{
			Sort: []datastoreport.SortField{
				datastoreport.Desc("createdAt"),
				datastoreport.Desc("_id"),
			},
			Limit: fetchLimit,
		}, &docs); err != nil {
			return nil, 0, fmt.Errorf("list outbox on store %q: %w", st.StoreID(), err)
		}
		merged = append(merged, docs...)
	}

	slices.SortFunc(merged, func(a, b outboxRecord) int {
		if c := cmp.Compare(b.CreatedAt, a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.recordID(), a.recordID())
	})

	start := (page - 1) * pageSize
	if start >= len(merged) {
		return []eventbusport.OutboxRecord{}, total, nil
	}
	end := min(start+pageSize, len(merged))
	out := make([]eventbusport.OutboxRecord, 0, end-start)
	for _, rec := range merged[start:end] {
		out = append(out, toPublicOutboxRecord(rec))
	}
	return out, total, nil
}

// ReplayDeadLetters transitions matching dead_letter (or unrouted) outbox rows back to
// pending with immediate nextAttemptAt and resets attempts to 0, then nudges workers.
func (r *Relay) ReplayDeadLetters(ctx context.Context, ids []string, topic string, limit int) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if r.registry == nil {
		return 0, errors.New("eventbus relay requires datastore.registry")
	}

	cleanIDs := make([]string, 0, len(ids))
	for _, raw := range ids {
		if trimmed := strings.TrimSpace(raw); trimmed != "" && !slices.Contains(cleanIDs, trimmed) {
			cleanIDs = append(cleanIDs, trimmed)
		}
	}
	topic = strings.TrimSpace(topic)
	if limit <= 0 {
		limit = 50
	}
	if limit > maxOutboxReplayLimit {
		limit = maxOutboxReplayLimit
	}

	nowMs := r.nowMillis()
	var replayed int64
	remaining := int64(limit)

	for _, st := range r.uniqueActiveStores() {
		if remaining <= 0 && len(cleanIDs) == 0 {
			break
		}
		if err := ctx.Err(); err != nil {
			return replayed, err
		}
		opCtx := st.DetachTx(ctx)
		col := st.Collection(OutboxCollection)

		preds := []datastoreport.Filter{
			st.producers,
			datastoreport.In("status", []string{StatusDeadLetter, StatusUnrouted}),
		}
		if len(cleanIDs) > 0 {
			preds = append(preds, datastoreport.In("_id", cleanIDs))
		}
		if topic != "" {
			preds = append(preds, datastoreport.Eq("topic", topic))
		}

		findLimit := remaining
		if len(cleanIDs) > 0 {
			findLimit = int64(len(cleanIDs))
		}
		var docs []outboxRecord
		if err := col.Find(opCtx, datastoreport.And(preds...), datastoreport.FindOptions{
			Sort:  []datastoreport.SortField{datastoreport.Asc("createdAt")},
			Limit: findLimit,
		}, &docs); err != nil {
			return replayed, fmt.Errorf("select dead_letter outbox on store %q: %w", st.StoreID(), err)
		}
		if len(docs) == 0 {
			continue
		}

		targetIDs := make([]string, 0, len(docs))
		for _, doc := range docs {
			targetIDs = append(targetIDs, doc.recordID())
		}
		mut := datastoreport.NewMutation().
			Set("status", StatusPending).
			Set("attempts", 0).
			Set("nextAttemptAt", nowMs).
			Unset("leaseUntil", "leaseToken", "lastError")
		res, err := col.UpdateMany(opCtx, datastoreport.And(
			datastoreport.In("_id", targetIDs),
			datastoreport.In("status", []string{StatusDeadLetter, StatusUnrouted}),
		), mut)
		if err != nil {
			return replayed, fmt.Errorf("replay dead_letter outbox on store %q: %w", st.StoreID(), err)
		}
		replayed += res.Modified
		remaining -= res.Modified
	}

	if replayed > 0 {
		r.nudgeLocal()
		r.publishBrokerNudge(ctx, topic)
	}
	return replayed, nil
}
