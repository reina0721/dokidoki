package hub

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/realtime/gateway/api"
)

type prioritySessionView interface {
	PrioritySend() <-chan api.Frame
	EvictSignal() <-chan struct{}
	CloseReason() string
}

type countingBroker struct {
	mu         sync.Mutex
	nextID     int
	subs       map[string]map[int]func(context.Context, []byte)
	activeSubs atomic.Int32
}

func newCountingBroker() *countingBroker {
	return &countingBroker{
		subs: make(map[string]map[int]func(context.Context, []byte)),
	}
}

func (b *countingBroker) Publish(ctx context.Context, channel string, payload []byte) error {
	b.mu.Lock()
	handlers := make([]func(context.Context, []byte), 0, len(b.subs[channel]))
	for _, fn := range b.subs[channel] {
		handlers = append(handlers, fn)
	}
	b.mu.Unlock()
	for _, fn := range handlers {
		fn(ctx, payload)
	}
	return nil
}

func (b *countingBroker) Subscribe(_ context.Context, channel string, handler func(context.Context, []byte)) (func(), error) {
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	if b.subs[channel] == nil {
		b.subs[channel] = make(map[int]func(context.Context, []byte))
	}
	b.subs[channel][id] = handler
	b.activeSubs.Add(1)
	b.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			if m := b.subs[channel]; m != nil {
				delete(m, id)
				if len(m) == 0 {
					delete(b.subs, channel)
				}
			}
			b.activeSubs.Add(-1)
			b.mu.Unlock()
		})
	}, nil
}

func TestPresenceLastSentAndBrokerSubscriptionsCleanedWhenRoomsEmpty(t *testing.T) {
	broker := newCountingBroker()
	eng, err := NewEngine(Options{
		Broker:           broker,
		PresenceInterval: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Drain(context.Background(), time.Second) })

	const roomCount = 24
	for i := range roomCount {
		room := "video:ephemeral-" + strconv.Itoa(i)
		sess, err := eng.OpenSession(t.Context(), "", 0, []string{room})
		if err != nil {
			t.Fatalf("open session %d: %v", i, err)
		}
		if i%2 == 0 {
			sess.Unsubscribe(room)
		}
		sess.Close()
	}

	eng.mu.Lock()
	leakedPresence := len(eng.presenceLastSent)
	leakedTimers := len(eng.presenceTimers)
	leakedRooms := len(eng.rooms)
	leakedSubs := len(eng.brokerSubs)
	eng.mu.Unlock()

	if leakedPresence != 0 {
		t.Fatalf("presenceLastSent leaked %d entries after all rooms emptied, want 0", leakedPresence)
	}
	if leakedTimers != 0 || leakedRooms != 0 || leakedSubs != 0 {
		t.Fatalf("engine state not clean: timers=%d rooms=%d brokerSubs=%d", leakedTimers, leakedRooms, leakedSubs)
	}
	if got := broker.activeSubs.Load(); got != 0 {
		t.Fatalf("broker active subscriptions = %d, want 0", got)
	}

	// Re-joining an emptied video room must emit presence immediately (not throttled by stale presenceLastSent).
	rejoined, err := eng.OpenSession(t.Context(), "", 0, []string{"video:ephemeral-0"})
	if err != nil {
		t.Fatalf("rejoin session: %v", err)
	}
	defer rejoined.Close()
	select {
	case f := <-rejoined.Send():
		if f.Event != "presence" {
			t.Fatalf("expected immediate presence frame after room re-creation, got %+v", f)
		}
	case <-time.After(time.Second):
		t.Fatal("presence frame was throttled by stale presenceLastSent state")
	}
}

func TestSTierPriorityQueueSurvivesBTierFloodAndEvictsZombieOnCriticalOverflow(t *testing.T) {
	eng, err := NewEngine(Options{
		PresenceInterval:   time.Hour,
		SendBuffer:         8,
		PrioritySendBuffer: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Drain(context.Background(), time.Second) })

	const room = "video:priority-stage"
	fast, err := eng.OpenSession(t.Context(), "acc-fast", 1, []string{room})
	if err != nil {
		t.Fatal(err)
	}
	defer fast.Close()
	fastPrio := fast.(prioritySessionView)

	stalled, err := eng.OpenSession(t.Context(), "acc-stalled", 2, []string{room})
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	stalledPrio := stalled.(prioritySessionView)

	// 1. Flood 64 normal B-tier danmaku frames without reading: B-tier drops excess frames WITHOUT disconnecting either session.
	for i := range 64 {
		if err := eng.PublishRoom(t.Context(), room, "danmaku.new", []byte(`{"seq":`+strconv.Itoa(i)+`}`)); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-stalledPrio.EvictSignal():
		t.Fatal("B-tier danmaku overflow must drop frames, not evict session")
	default:
	}
	if got := eng.RoomOnlineCount(room); got != 2 {
		t.Fatalf("RoomOnlineCount after B-tier flood = %d, want 2", got)
	}

	// 2. While B-tier buffer is 100% full on stalled session, publish 4 critical S-tier events.
	criticalEvents := []string{"notification.new", "moderation.warn", "payment.settled", "gift.combo"}
	for _, ev := range criticalEvents {
		if err := eng.PublishRoom(t.Context(), room, ev, []byte(`{"critical":true}`)); err != nil {
			t.Fatal(err)
		}
	}

	// Fast consumer drains all 4 S-tier critical events from dedicated PrioritySend() ahead of B-tier backlog.
	for _, wantEv := range criticalEvents {
		select {
		case f := <-fastPrio.PrioritySend():
			if f.Event != wantEv {
				t.Fatalf("fast PrioritySend event = %q, want %q", f.Event, wantEv)
			}
		case <-time.After(time.Second):
			t.Fatalf("fast consumer missing critical event %q", wantEv)
		}
	}

	// Stalled consumer has not read any of its 4 S-tier frames yet, so it is at 4/4 capacity and still alive.
	select {
	case <-stalledPrio.EvictSignal():
		t.Fatal("stalled consumer should not be evicted before S-tier buffer overflows")
	default:
	}

	// 3. One more critical S-tier event overflows stalled consumer's 4-slot priority buffer -> immediate eviction!
	if err := eng.PublishRoom(t.Context(), room, "notification.new", []byte(`{"overflow":true}`)); err != nil {
		t.Fatal(err)
	}

	select {
	case <-stalledPrio.EvictSignal():
	case <-time.After(time.Second):
		t.Fatal("expected stalled consumer to be evicted on S-tier critical buffer overflow")
	}
	if reason := stalledPrio.CloseReason(); reason != CloseReasonSlowConsumer {
		t.Fatalf("stalled CloseReason = %q, want %q", reason, CloseReasonSlowConsumer)
	}
	if got := eng.RoomOnlineCount(room); got != 1 {
		t.Fatalf("RoomOnlineCount after zombie eviction = %d, want 1 (only fast consumer remaining)", got)
	}

	// Fast consumer remained unaffected and received the 5th critical frame cleanly.
	select {
	case f := <-fastPrio.PrioritySend():
		if f.Event != "notification.new" || string(f.Payload) != `{"overflow":true}` {
			t.Fatalf("fast consumer got unexpected 5th critical frame: %+v", f)
		}
	case <-time.After(time.Second):
		t.Fatal("fast consumer missed 5th critical frame")
	}
}

func TestChannelAccessBoundariesAnonymousAuthenticatedAndTicketGrants(t *testing.T) {
	eng, err := NewEngine(Options{PresenceInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Drain(context.Background(), time.Second) })

	// Anonymous: only public video:* allowed.
	if err := eng.ValidateChannel("video:pub-1", ""); err != nil {
		t.Fatalf("anonymous public video rejected: %v", err)
	}
	for _, denied := range []string{"user:acc-1", "room:lobby", "room:private_1", "private:jury"} {
		if err := eng.ValidateChannel(denied, ""); !errors.Is(err, ErrUnauthorizedChannel) {
			t.Fatalf("anonymous ValidateChannel(%q) err = %v, want ErrUnauthorizedChannel", denied, err)
		}
	}

	// Authenticated without explicit private room grant: own user:*, video:*, and standard room:* allowed; cross-user and private rooms denied.
	for _, allowed := range []string{"user:acc-1", "video:pub-1", "room:lobby", "room:debate_42"} {
		if err := eng.ValidateChannel(allowed, "acc-1"); err != nil {
			t.Fatalf("authenticated ValidateChannel(%q) rejected: %v", allowed, err)
		}
	}
	for _, denied := range []string{"user:acc-2", "room:private_vip", "room:private-vip", "private:jury"} {
		if err := eng.ValidateChannel(denied, "acc-1"); !errors.Is(err, ErrUnauthorizedChannel) {
			t.Fatalf("authenticated ValidateChannel(%q) err = %v, want ErrUnauthorizedChannel", denied, err)
		}
	}

	// Explicit signed ticket grant permits the exact granted private room while still blocking ungranted private rooms.
	sess, err := eng.OpenSessionWithGrants(
		t.Context(),
		"acc-1",
		1,
		[]string{"user:acc-1", "private:jury-7", "room:private_watch"},
		[]string{"video:pub-1"},
	)
	if err != nil {
		t.Fatalf("OpenSessionWithGrants failed: %v", err)
	}
	defer sess.Close()

	if err := sess.Subscribe(t.Context(), "private:other-jury"); !errors.Is(err, ErrUnauthorizedChannel) {
		t.Fatalf("expected ungranted private room subscribe to fail with ErrUnauthorizedChannel, got %v", err)
	}
}

func TestNormalizeOriginHybridWebViewAndBlockedPseudoSchemes(t *testing.T) {
	for raw, want := range map[string]string{
		"https://dokidoki.example": "https://dokidoki.example",
		"tauri://localhost":        "tauri://localhost",
		"https://tauri.localhost":  "https://tauri.localhost",
		"capacitor://localhost":    "capacitor://localhost",
		"dokidoki://localhost":     "dokidoki://localhost",
		"*":                        "*",
	} {
		got, ok := NormalizeOrigin(raw)
		if !ok || got != want {
			t.Fatalf("NormalizeOrigin(%q) = (%q, %v), want (%q, true)", raw, got, ok, want)
		}
	}
	for _, bad := range []string{
		"",
		"file:///etc/passwd",
		"javascript://localhost",
		"data://localhost",
		"blob://localhost",
		"https://*.dokidoki.example",
		"https://user:pass@dokidoki.example",
		"tauri://localhost/extra/path",
		"tauri://localhost?x=1",
	} {
		if got, ok := NormalizeOrigin(bad); ok {
			t.Fatalf("NormalizeOrigin(%q) unexpectedly succeeded with %q", bad, got)
		}
	}
}
