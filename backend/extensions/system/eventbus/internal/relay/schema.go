// Package relay implements the engine-agnostic transactional outbox publisher,
// leased multi-replica outbox relay worker, and consumer-side idempotent inbox.
package relay

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	eventbusport "github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
)

const (
	OutboxCollection = "_outbox_events"
	InboxCollection  = "_inbox_processed"
	NudgeChannel     = "eventbus:nudge"

	StatusPending    = "pending"
	StatusProcessing = "processing"
	StatusUnrouted   = "unrouted"
	StatusDelivered  = "delivered"
	StatusDeadLetter = "dead_letter"
)

// outboxRecord is the persisted representation of one domain event in _outbox_events.
type outboxRecord struct {
	DocID         string            `json:"_id" store:"_id"`
	ID            string            `json:"id" store:"id"`
	Topic         string            `json:"topic" store:"topic"`
	AggregateKey  string            `json:"aggregateKey,omitempty" store:"aggregateKey,omitempty"`
	Producer      string            `json:"producer" store:"producer"`
	OccurredAt    int64             `json:"occurredAt" store:"occurredAt"`
	Payload       json.RawMessage   `json:"payload,omitempty" store:"payload,omitempty"`
	Headers       map[string]string `json:"headers,omitempty" store:"headers,omitempty"`
	Status        string            `json:"status" store:"status"`
	Attempts      int               `json:"attempts" store:"attempts"`
	NextAttemptAt int64             `json:"nextAttemptAt" store:"nextAttemptAt"`
	LeaseUntil    int64             `json:"leaseUntil,omitempty" store:"leaseUntil,omitempty"`
	LeaseToken    string            `json:"leaseToken,omitempty" store:"leaseToken,omitempty"`
	CreatedAt     int64             `json:"createdAt" store:"createdAt"`
	DeliveredAt   int64             `json:"deliveredAt,omitempty" store:"deliveredAt,omitempty"`
	DeliveredSubs []string          `json:"deliveredSubs,omitempty" store:"deliveredSubs,omitempty"`
	LastError     string            `json:"lastError,omitempty" store:"lastError,omitempty"`
}

func (r outboxRecord) recordID() string {
	if r.ID != "" {
		return r.ID
	}
	return r.DocID
}

func (r outboxRecord) toEvent() eventbusport.Event {
	var headers map[string]string
	if len(r.Headers) > 0 {
		headers = maps.Clone(r.Headers)
	}
	var payload json.RawMessage
	if len(r.Payload) > 0 {
		payload = slices.Clone(r.Payload)
	}
	return eventbusport.Event{
		ID:           r.recordID(),
		Topic:        r.Topic,
		AggregateKey: r.AggregateKey,
		Producer:     r.Producer,
		OccurredAt:   r.OccurredAt,
		Payload:      payload,
		Headers:      headers,
	}
}

// inboxRecord is the persisted idempotency marker in a consumer's _inbox_processed collection.
type inboxRecord struct {
	Owner       string `json:"owner" store:"owner"`
	DocID       string `json:"_id" store:"_id"`
	Consumer    string `json:"consumer" store:"consumer"`
	EventID     string `json:"eventId" store:"eventId"`
	Topic       string `json:"topic" store:"topic"`
	ProcessedAt int64  `json:"processedAt" store:"processedAt"`
}

// inboxDocID builds a collision-free deterministic primary key for (consumer, eventID).
func inboxDocID(consumer, eventID string) string {
	return fmt.Sprintf("%d:%s:%s", len(consumer), consumer, eventID)
}

// OutboxCollectionSpec returns the declarative collection and index specification for _outbox_events.
func OutboxCollectionSpec() datastoreport.CollectionSpec {
	return datastoreport.CollectionSpec{
		Name: OutboxCollection, OwnerField: "producer",
		PrimaryKey: "_id",
		Indexes: []datastoreport.IndexSpec{
			{
				Name: "idx_outbox_pending_due",
				Keys: []datastoreport.IndexKey{
					datastoreport.AscKey("status"),
					datastoreport.AscKey("nextAttemptAt"),
				},
			},
			{
				Name: "idx_outbox_processing_lease",
				Keys: []datastoreport.IndexKey{
					datastoreport.AscKey("status"),
					datastoreport.AscKey("leaseUntil"),
				},
			},
			{
				Name: "idx_outbox_topic_created",
				Keys: []datastoreport.IndexKey{
					datastoreport.AscKey("topic"),
					datastoreport.AscKey("createdAt"),
				},
			},
		},
	}
}

// InboxCollectionSpec returns the declarative collection and unique index specification for _inbox_processed.
func InboxCollectionSpec() datastoreport.CollectionSpec {
	return datastoreport.CollectionSpec{
		Name: InboxCollection, OwnerField: "owner",
		PrimaryKey: "_id",
		Indexes: []datastoreport.IndexSpec{
			{
				Name: "uniq_inbox_consumer_event",
				Keys: []datastoreport.IndexKey{
					datastoreport.AscKey("consumer"),
					datastoreport.AscKey("eventId"),
				},
				Unique: true,
			},
		},
	}
}

// Schema declares both sides of the relay on every routed data endpoint.
func Schema() datastoreport.SchemaSpec {
	return datastoreport.SchemaSpec{ID: "eventbus", Collections: []datastoreport.CollectionSpec{OutboxCollectionSpec(), InboxCollectionSpec()}}
}
