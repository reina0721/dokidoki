package eventbus_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
)

func TestEventValidationAndMarshalPayload(t *testing.T) {
	payload, err := eventbus.MarshalPayload(map[string]any{"orderId": "ord_1", "amount": 500})
	if err != nil {
		t.Fatalf("MarshalPayload: %v", err)
	}
	ev := eventbus.Event{
		Topic:        "commerce.order.paid",
		AggregateKey: "ord_1",
		Payload:      payload,
	}
	if err := ev.Validate(); err != nil {
		t.Fatalf("expected valid event, got %v", err)
	}
	if err := (eventbus.Event{Payload: json.RawMessage(`{}`)}).Validate(); !errors.Is(err, eventbus.ErrInvalidEvent) {
		t.Fatalf("expected ErrInvalidEvent for empty topic, got %v", err)
	}
	if err := (eventbus.Event{Topic: "x", Payload: json.RawMessage(`{bad`)}).Validate(); !errors.Is(err, eventbus.ErrInvalidEvent) {
		t.Fatalf("expected ErrInvalidEvent for bad json, got %v", err)
	}
}
