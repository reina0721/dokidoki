// Package realtime defines vendor-neutral contracts for cross-replica message
// broadcasting, room/user live event publishing, and graceful stream draining.
package realtime

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

const (
	roomBrokerPrefix = "rt:room:"
	userBrokerPrefix = "rt:user:"
)

// RoomBrokerTopic returns the canonical cross-node pub/sub topic for a room key
// (e.g. "video:<uuid>" -> "rt:room:video:<uuid>"). Idempotent if already prefixed.
func RoomBrokerTopic(roomKey string) string {
	trimmed := strings.TrimSpace(roomKey)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, roomBrokerPrefix) {
		return trimmed
	}
	return roomBrokerPrefix + trimmed
}

// UserBrokerTopic returns the canonical cross-node pub/sub topic for an account ID
// (e.g. "<accountId>" -> "rt:user:<accountId>"). Idempotent if already prefixed.
func UserBrokerTopic(accountID string) string {
	trimmed := strings.TrimSpace(accountID)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, userBrokerPrefix) {
		return trimmed
	}
	trimmed = strings.TrimPrefix(trimmed, "user:")
	if trimmed == "" {
		return ""
	}
	return userBrokerPrefix + trimmed
}

// Envelope carries one realtime event frame routed to a room or user channel.
type Envelope struct {
	Channel   string `json:"channel"`
	Event     string `json:"event"`
	Payload   []byte `json:"payload"`
	Timestamp int64  `json:"timestamp"`
}

// BrokerFrame is the canonical wire payload published over Broker topics,
// carrying OriginNode so multi-pod hubs can suppress self-echo while gateways
// decode the embedded Envelope uniformly.
type BrokerFrame struct {
	OriginNode string   `json:"origin,omitempty"`
	Envelope   Envelope `json:"env"`
}

// EncodeBrokerFrame serializes an Envelope with optional origin-node metadata.
func EncodeBrokerFrame(originNode string, env Envelope) ([]byte, error) {
	return json.Marshal(BrokerFrame{
		OriginNode: originNode,
		Envelope:   env,
	})
}

// DecodeBrokerFrame decodes either a wrapped BrokerFrame or a bare Envelope
// from a Broker subscription callback.
func DecodeBrokerFrame(raw []byte) (originNode string, env Envelope, ok bool) {
	if len(raw) == 0 {
		return "", Envelope{}, false
	}
	var wrapped BrokerFrame
	if err := json.Unmarshal(raw, &wrapped); err == nil && wrapped.Envelope.Event != "" {
		return wrapped.OriginNode, wrapped.Envelope, true
	}
	var bare Envelope
	if err := json.Unmarshal(raw, &bare); err == nil && bare.Event != "" {
		return "", bare, true
	}
	return "", Envelope{}, false
}

// IsCriticalEvent reports whether an event belongs to the high-priority delivery
// tier (notifications, moderation/account control, financial/gift settlements) that
// must never be silently dropped behind low-priority danmaku or presence bursts.
func IsCriticalEvent(event string) bool {
	e := strings.ToLower(strings.TrimSpace(event))
	if e == "" {
		return false
	}
	switch {
	case strings.HasPrefix(e, "notification."),
		strings.HasPrefix(e, "moderation."),
		strings.HasPrefix(e, "system."),
		strings.HasPrefix(e, "control."),
		strings.HasPrefix(e, "commerce."),
		strings.HasPrefix(e, "payment."),
		strings.HasPrefix(e, "gift."),
		strings.HasPrefix(e, "session."):
		return true
	default:
		return false
	}
}

// Broker is the vendor-neutral cross-instance pub/sub contract ("realtime.broker@1").
// Single-node deployments use an in-process implementation; multi-replica clusters
// plug in an external message backplane without touching domain leaves.
type Broker interface {
	Publish(ctx context.Context, channel string, payload []byte) error
	Subscribe(ctx context.Context, channel string, handler func(ctx context.Context, payload []byte)) (unsubscribe func(), err error)
}

// Publisher is the narrow domain-facing push port ("realtime.publish@1").
type Publisher interface {
	PublishRoom(ctx context.Context, roomKey, event string, payload []byte) error
	PublishUser(ctx context.Context, accountID, event string, payload []byte) error
}

// PublishRoom is a nil-safe helper for optional domain realtime hooks.
func PublishRoom(ctx context.Context, p Publisher, roomKey, event string, payload []byte) error {
	if p == nil || roomKey == "" || event == "" {
		return nil
	}
	return p.PublishRoom(ctx, roomKey, event, payload)
}

// PublishUser is a nil-safe helper for optional user-targeted realtime hooks.
func PublishUser(ctx context.Context, p Publisher, accountID, event string, payload []byte) error {
	if p == nil || accountID == "" || event == "" {
		return nil
	}
	return p.PublishUser(ctx, accountID, event, payload)
}

// DrainHook is contributed to "realtime.drain@1" so the streaming HTTP listener
// notifies all connected sessions to disconnect with jittered backoff before
// awaiting connection goroutine completion.
type DrainHook struct {
	ID    string
	Drain func(ctx context.Context, grace time.Duration) error
}

// DrainSink collects drain hooks for the streaming listener.
type DrainSink interface {
	AddDrainHook(DrainHook) error
}
