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
