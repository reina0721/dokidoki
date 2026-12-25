// Package eventbus declares engine-agnostic domain event publishing backed by
// single-domain transactional outboxes and idempotent cross-domain consumers.
package eventbus

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

var (
	ErrInvalidEvent        = errors.New("eventbus: invalid domain event")
	ErrPublisherClosed     = errors.New("eventbus: publisher unavailable")
	ErrDuplicateSubscriber = errors.New("eventbus: duplicate subscriber ID")
)

// Event represents one immutable domain event persisted atomically inside its
// producer's local transaction outbox before asynchronous delivery across domains.
type Event struct {
	ID           string            `json:"id" store:"id"`
	Topic        string            `json:"topic" store:"topic"`
	AggregateKey string            `json:"aggregateKey,omitempty" store:"aggregateKey,omitempty"`
	Producer     string            `json:"producer" store:"producer"`
	OccurredAt   int64             `json:"occurredAt" store:"occurredAt"`
	Payload      json.RawMessage   `json:"payload" store:"payload"`
	Headers      map[string]string `json:"headers,omitempty" store:"headers,omitempty"`
}

// Validate verifies required structural fields on e.
func (e Event) Validate() error {
	if strings.TrimSpace(e.Topic) == "" {
		return ErrInvalidEvent
	}
	if len(e.Payload) > 0 && !json.Valid(e.Payload) {
		return ErrInvalidEvent
	}
	return nil
}

// MarshalPayload encodes value into an Event payload.
func MarshalPayload(v any) (json.RawMessage, error) {
	if v == nil {
		return json.RawMessage(`{}`), nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// Publisher is a consumer-scoped outbox publisher bound to one producing extension.
// Calling Publish inside the producer's datastore.WithinTx context writes the event
// atomically into the producer's own DataStore outbox within that same local transaction.
type Publisher interface {
	Publish(ctx context.Context, ev Event) error
}

// Handler consumes one domain event idempotently. Returning a non-nil error triggers
// bounded exponential backoff retry and eventual dead-letter recording.
type Handler func(ctx context.Context, ev Event) error

// Subscription is contributed passively by consuming extensions to slot "eventbus.subscribers@1".
type Subscription struct {
	ID         string
	Topic      string
	Consumer   string
	MaxRetries int
	// Deduplicate runs Handle and the inbox marker in one consumer-owned transaction.
	// External effects still require an idempotency key.
	Deduplicate bool
	Handle      Handler
}

// SubscriberSink collects domain event subscriptions during assembly.
type SubscriberSink interface {
	AddSubscription(Subscription) error
}

// DeliveryStats summarizes outbox and dead-letter health for diagnostics and Console APIs.
type DeliveryStats struct {
	PendingCount    int64 `json:"pendingCount"`
	UnroutedCount   int64 `json:"unroutedCount"`
	DeliveredCount  int64 `json:"deliveredCount"`
	DeadLetterCount int64 `json:"deadLetterCount"`
}

// OutboxRecord is a safe read-model projection of one transactional outbox row.
type OutboxRecord struct {
	ID            string   `json:"id"`
	Topic         string   `json:"topic"`
	AggregateKey  string   `json:"aggregateKey,omitempty"`
	Producer      string   `json:"producer"`
	Status        string   `json:"status"`
	Attempts      int      `json:"attempts"`
	NextAttemptAt int64    `json:"nextAttemptAt"`
	CreatedAt     int64    `json:"createdAt"`
	DeliveredAt   int64    `json:"deliveredAt,omitempty"`
	DeliveredSubs []string `json:"deliveredSubs,omitempty"`
	LastError     string   `json:"lastError,omitempty"`
}

// OutboxFilter filters persisted transactional outbox records for SRE inspection.
type OutboxFilter struct {
	Status   string
	Topic    string
	Producer string
	Page     int
	PageSize int
}

// OutboxAdmin exposes read-only outbox inspection and explicit dead-letter replay ("eventbus.admin@1").
type OutboxAdmin interface {
	Stats(ctx context.Context) (DeliveryStats, error)
	ListOutbox(ctx context.Context, filter OutboxFilter) ([]OutboxRecord, int64, error)
	ReplayDeadLetters(ctx context.Context, ids []string, topic string, limit int) (int64, error)
}
