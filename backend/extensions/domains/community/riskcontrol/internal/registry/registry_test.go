package registry

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
)

func TestRollbackHooksValidationAndResolution(t *testing.T) {
	hooks := NewRollbackHooks()
	noop := func(context.Context, string, int64, string) error { return nil }

	if err := hooks.AddCounterRollbackHook(content.CounterRollbackHook{Kind: "", Rollback: noop}); err == nil {
		t.Fatal("expected error for empty kind")
	}
	if err := hooks.AddCounterRollbackHook(content.CounterRollbackHook{Kind: "video.views", Rollback: nil}); err == nil {
		t.Fatal("expected error for nil rollback callback")
	}
	if err := hooks.AddCounterRollbackHook(content.CounterRollbackHook{Kind: "Video.Views", Rollback: noop}); err != nil {
		t.Fatalf("unexpected add error: %v", err)
	}
	if err := hooks.AddCounterRollbackHook(content.CounterRollbackHook{Kind: "video.views", Rollback: noop}); err == nil {
		t.Fatal("expected duplicate kind error")
	}
	if err := hooks.AddCounterRollbackHook(content.CounterRollbackHook{Kind: "fake_likes", Rollback: noop}); err != nil {
		t.Fatalf("unexpected add error: %v", err)
	}
	if err := hooks.AddCounterRollbackHook(content.CounterRollbackHook{Kind: "creator", Rollback: noop}); err != nil {
		t.Fatalf("unexpected add error: %v", err)
	}

	reg := hooks.Seal()
	if err := hooks.AddCounterRollbackHook(content.CounterRollbackHook{Kind: "late", Rollback: noop}); err == nil {
		t.Fatal("expected error adding after seal")
	}

	if got, ok := reg.Resolve(api.IncidentKindFakeViews, "video"); !ok || got.Kind != "video.views" {
		t.Fatalf("Resolve(fake_views, video) = (%+v, %v), want video.views", got, ok)
	}
	if got, ok := reg.Resolve(api.IncidentKindFakeLikes, "video"); !ok || got.Kind != "fake_likes" {
		t.Fatalf("Resolve(fake_likes, video) = (%+v, %v), want fake_likes", got, ok)
	}
	if got, ok := reg.Resolve(api.IncidentKindFakeFollows, "creator"); !ok || got.Kind != "creator" {
		t.Fatalf("Resolve(fake_follows, creator) = (%+v, %v), want creator", got, ok)
	}
	if _, ok := reg.Resolve(api.IncidentKindFakeViews, "article"); ok {
		t.Fatal("expected no match for unregistered target/metric")
	}
	if kinds := reg.Kinds(); len(kinds) != 3 {
		t.Fatalf("Kinds() = %v, want 3 sorted kinds", kinds)
	}
}
