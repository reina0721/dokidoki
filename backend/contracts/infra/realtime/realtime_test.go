package realtime_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
)

func TestBrokerTopicsAndFrameRoundTrip(t *testing.T) {
	t.Parallel()

	if got := realtime.RoomBrokerTopic("video:123"); got != "rt:room:video:123" {
		t.Fatalf("RoomBrokerTopic = %q, want rt:room:video:123", got)
	}
	if got := realtime.RoomBrokerTopic("rt:room:video:123"); got != "rt:room:video:123" {
		t.Fatalf("RoomBrokerTopic idempotent = %q", got)
	}
	if got := realtime.UserBrokerTopic("acc-9"); got != "rt:user:acc-9" {
		t.Fatalf("UserBrokerTopic = %q, want rt:user:acc-9", got)
	}
	if got := realtime.UserBrokerTopic("user:acc-9"); got != "rt:user:acc-9" {
		t.Fatalf("UserBrokerTopic stripped user: = %q", got)
	}

	env := realtime.Envelope{
		Channel:   "video:123",
		Event:     "danmaku.new",
		Payload:   []byte(`{"text":"666"}`),
		Timestamp: 1700000000000,
	}
	raw, err := realtime.EncodeBrokerFrame("node-a", env)
	if err != nil {
		t.Fatalf("EncodeBrokerFrame: %v", err)
	}
	origin, decoded, ok := realtime.DecodeBrokerFrame(raw)
	if !ok || origin != "node-a" || decoded.Event != "danmaku.new" || decoded.Channel != "video:123" {
		t.Fatalf("DecodeBrokerFrame = (%q, %+v, %v)", origin, decoded, ok)
	}

	if !realtime.IsCriticalEvent("notification.new") || !realtime.IsCriticalEvent("commerce.settled") {
		t.Fatal("expected notification.new and commerce.settled to be critical")
	}
	if realtime.IsCriticalEvent("danmaku.new") || realtime.IsCriticalEvent("presence.update") {
		t.Fatal("expected danmaku.new and presence.update to be non-critical")
	}
}
