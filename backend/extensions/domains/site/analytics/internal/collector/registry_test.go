package collector

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
)

func TestCollectorsLifecycleAndFailureIsolation(t *testing.T) {
	rec := NewCollectors()
	if err := rec.AddCollector(api.CollectorSpec{Name: "", Collect: func(context.Context, string) (map[string]int64, error) { return nil, nil }}); err == nil {
		t.Fatal("expected error for empty collector name")
	}
	if err := rec.AddCollector(api.CollectorSpec{Name: "moderation", Collect: nil}); err == nil {
		t.Fatal("expected error for nil Collect function")
	}
	if got := rec.Name(api.CollectorSpec{Name: "  Moderation "}); got != "moderation" {
		t.Fatalf("unexpected normalized identity %q", got)
	}

	if err := rec.AddCollector(api.CollectorSpec{
		Name: "moderation",
		Collect: func(context.Context, string) (map[string]int64, error) {
			return map[string]int64{"moderation.backlog": 42}, nil
		},
	}); err != nil {
		t.Fatalf("add moderation collector: %v", err)
	}
	if err := rec.AddCollector(api.CollectorSpec{
		Name: "MODERATION",
		Collect: func(context.Context, string) (map[string]int64, error) {
			return nil, nil
		},
	}); err == nil {
		t.Fatal("expected duplicate collector rejection")
	}
	if err := rec.AddCollector(api.CollectorSpec{
		Name: "failing",
		Collect: func(context.Context, string) (map[string]int64, error) {
			return nil, errors.New("boom")
		},
	}); err != nil {
		t.Fatalf("add failing collector: %v", err)
	}

	reg := rec.Seal()
	if err := rec.AddCollector(api.CollectorSpec{
		Name:    "late",
		Collect: func(context.Context, string) (map[string]int64, error) { return nil, nil },
	}); err == nil {
		t.Fatal("expected post-seal rejection")
	}

	var failedNames []string
	counters := reg.CollectAll(t.Context(), "2026-12-06", func(name string, _ error) {
		failedNames = append(failedNames, name)
	})
	if len(failedNames) != 1 || failedNames[0] != "failing" {
		t.Fatalf("expected failing collector error callback, got %v", failedNames)
	}
	if counters["moderation.backlog"] != 42 {
		t.Fatalf("expected moderation.backlog=42 despite sibling failure, got %+v", counters)
	}
}

func TestCollectAllPreservesDistinctKeysAndSumsIdenticalKeys(t *testing.T) {
	rec := NewCollectors()
	if err := rec.AddCollector(api.CollectorSpec{
		Name: "orders",
		Collect: func(context.Context, string) (map[string]int64, error) {
			return map[string]int64{
				"orders.revenue.gross_cents": 1500,
				"revenue.gross_cents":        400,
			}, nil
		},
	}); err != nil {
		t.Fatalf("add orders collector: %v", err)
	}
	if err := rec.AddCollector(api.CollectorSpec{
		Name: "membership",
		Collect: func(context.Context, string) (map[string]int64, error) {
			return map[string]int64{
				"membership.revenue.gross_cents": 2500,
				"revenue.gross_cents":            600,
			}, nil
		},
	}); err != nil {
		t.Fatalf("add membership collector: %v", err)
	}

	counters := rec.Seal().CollectAll(t.Context(), "2026-12-06", nil)
	if counters["orders.revenue.gross_cents"] != 1500 {
		t.Fatalf("expected orders.revenue.gross_cents=1500, got %+v", counters)
	}
	if counters["membership.revenue.gross_cents"] != 2500 {
		t.Fatalf("expected membership.revenue.gross_cents=2500, got %+v", counters)
	}
	if counters["revenue.gross_cents"] != 1000 {
		t.Fatalf("expected colliding revenue.gross_cents to sum to 1000, got %+v", counters)
	}
}
