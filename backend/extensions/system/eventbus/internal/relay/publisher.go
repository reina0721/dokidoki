package relay

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	eventbusport "github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

const defaultNudgeTimeout = 500 * time.Millisecond

type scopedPublisher struct {
	relay    *Relay
	scope    spi.ConsumerScope
	producer string
	store    datastoreport.Store
}

var _ eventbusport.Publisher = (*scopedPublisher)(nil)

// Publish validates ev and writes an outbox record into the producer scope's own
// DataStore using the caller's exact context so local WithinTx commits or rolls
// back atomically with the business mutation.
func (p *scopedPublisher) Publish(ctx context.Context, ev eventbusport.Event) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.relay.isClosed() {
		return eventbusport.ErrPublisherClosed
	}
	if err := ev.Validate(); err != nil {
		return err
	}

	store, err := p.resolveStore()
	if err != nil {
		return err
	}

	id := strings.TrimSpace(ev.ID)
	if id == "" {
		id = datastoreport.NewID()
	}
	topic := strings.TrimSpace(ev.Topic)
	nowMs := p.relay.nowMillis()
	occurredAt := ev.OccurredAt
	if occurredAt == 0 {
		occurredAt = nowMs
	}

	var headers map[string]string
	if len(ev.Headers) > 0 {
		headers = maps.Clone(ev.Headers)
	}
	var payload []byte
	if len(ev.Payload) > 0 {
		payload = slices.Clone(ev.Payload)
	}

	rec := outboxRecord{
		DocID:         id,
		ID:            id,
		Topic:         topic,
		AggregateKey:  strings.TrimSpace(ev.AggregateKey),
		Producer:      p.producer,
		OccurredAt:    occurredAt,
		Payload:       payload,
		Headers:       headers,
		Status:        StatusPending,
		Attempts:      0,
		NextAttemptAt: nowMs,
		CreatedAt:     nowMs,
	}

	// Lazily ensure outbox indexes only outside an active transaction so DDL never
	// conflicts with an open local write transaction.
	if transaction.OwnerFrom(ctx) == "" {
		p.relay.ensureOutbox(ctx, store)
	}

	if err := store.Collection(OutboxCollection).InsertOne(ctx, rec); err != nil {
		return err
	}

	p.relay.nudgeLocal()
	p.relay.publishBrokerNudge(store.DetachTx(ctx), topic)
	return nil
}

func (p *scopedPublisher) resolveStore() (datastoreport.Store, error) {
	if p.store != nil {
		return p.store, nil
	}
	st, err := p.relay.registry.StoreForScope(p.scope)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, datastoreport.ErrUnavailable
	}
	return st, nil
}
