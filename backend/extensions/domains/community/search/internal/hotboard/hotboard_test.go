package hotboard_test

import (
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/hotboard"
)

func TestActorKeyHashingAndAntiSpamDedupeDecayCuration(t *testing.T) {
	acctKey := hotboard.ActorKey("acct-42", "192.0.2.10:12345")
	if acctKey != "acct:acct-42" {
		t.Fatalf("ActorKey(account) = %q, want acct:acct-42", acctKey)
	}
	ipKey1 := hotboard.ActorKey("", "203.0.113.5:4444")
	ipKey2 := hotboard.ActorKey("", "203.0.113.5:5555")
	if ipKey1 != ipKey2 || !strings.HasPrefix(ipKey1, "ip:") || strings.Contains(ipKey1, "203.0.113.5") {
		t.Fatalf("ActorKey(IP) must strip port and hash raw IP: k1=%q k2=%q", ipKey1, ipKey2)
	}

	now := time.Date(2026, 6, 1, 12, 30, 0, 0, time.UTC).UnixMilli()
	bucketNow := hotboard.TruncateHourUTC(now)
	bucketOld := bucketNow - int64(24*time.Hour/time.Millisecond)

	var events []api.HotEvent
	// Single spammer searches "spamword" 200 times in the same hour -> MUST count as 1 unique actor!
	for range 200 {
		events = append(events, api.HotEvent{
			BucketHour:      bucketNow,
			Query:           "spamword",
			NormalizedQuery: "spamword",
			ActorKey:        "acct:bot-1",
			CreatedAt:       now,
		})
	}
	// Three distinct users search "fresh-hit" in current hour.
	for _, actor := range []string{"acct:u1", "acct:u2", "acct:u3"} {
		events = append(events, api.HotEvent{
			BucketHour:      bucketNow,
			Query:           "Fresh-Hit",
			NormalizedQuery: "fresh-hit",
			ActorKey:        actor,
			CreatedAt:       now,
		})
	}
	// Three distinct users searched "stale-hit" 24h ago (2 half-lives -> weight 0.25 each = 0.75 < spamword 1.0).
	for _, actor := range []string{"acct:u1", "acct:u2", "acct:u3"} {
		events = append(events, api.HotEvent{
			BucketHour:      bucketOld,
			Query:           "stale-hit",
			NormalizedQuery: "stale-hit",
			ActorKey:        actor,
			CreatedAt:       bucketOld,
		})
	}
	// Four distinct users searched "banned-word" -> must be excluded when blocked.
	for _, actor := range []string{"acct:u1", "acct:u2", "acct:u3", "acct:u4"} {
		events = append(events, api.HotEvent{
			BucketHour:      bucketNow,
			Query:           "banned-word",
			NormalizedQuery: "banned-word",
			ActorKey:        actor,
			CreatedAt:       now,
		})
	}

	existing := []api.HotTerm{
		{NormalizedQuery: "pinned-event", DisplayQuery: "Pinned Event", Pinned: true, PinOrder: 1},
		{NormalizedQuery: "banned-word", DisplayQuery: "banned-word", Blocked: true},
	}

	computed := hotboard.ComputeBoard(events, existing, now, 12.0, 50)
	visible := hotboard.RankVisible(computed, 10)
	if len(visible) != 4 {
		t.Fatalf("expected 4 visible terms (pinned + fresh-hit + spamword + stale-hit), got %+v", visible)
	}
	if visible[0].NormalizedQuery != "pinned-event" || !visible[0].Pinned {
		t.Fatalf("expected pinned term first, got %+v", visible[0])
	}
	if visible[1].NormalizedQuery != "fresh-hit" || visible[1].UniqueActors != 3 {
		t.Fatalf("expected fresh-hit second with 3 actors, got %+v", visible[1])
	}
	if visible[2].NormalizedQuery != "spamword" || visible[2].UniqueActors != 1 {
		t.Fatalf("expected spamword deduplicated to 1 actor, got %+v", visible[2])
	}
	if visible[3].NormalizedQuery != "stale-hit" || visible[3].Score >= visible[1].Score {
		t.Fatalf("expected stale-hit decayed below fresh-hit, got %+v", visible[3])
	}
	for _, item := range visible {
		if item.NormalizedQuery == "banned-word" {
			t.Fatalf("blocked term must never appear in visible board")
		}
	}
}
