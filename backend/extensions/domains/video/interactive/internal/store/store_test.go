package store

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestInteractiveStoreGraphReachIdempotencyAndStats(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	src := mongoadapters.ForDatabase(db)
	if err := EnsureIndexes(ctx, db, docconn.Adapters{}); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
	st := &InteractiveStore{DB: src.Connection()}
	vid := "01950000-0000-7000-8000-000000000900"
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC).UnixMilli()

	saved, err := st.UpsertGraph(ctx, api.Graph{
		VideoUUID:   vid,
		EntryNodeID: "start",
		Nodes: []api.Node{
			{
				NodeID: "start",
				PartID: "1",
				Title:  "Start",
				Choices: []api.Choice{
					{ChoiceID: "c1", Label: "Good", TriggerAtSeconds: 5, DurationSeconds: 5, TargetNodeID: "e_good"},
					{ChoiceID: "c2", Label: "Bad", TriggerAtSeconds: 5, DurationSeconds: 5, TargetNodeID: "e_bad"},
				},
			},
			{NodeID: "e_good", PartID: "2", IsEnding: true, EndingCode: "good", EndingTitle: "Good End"},
			{NodeID: "e_bad", PartID: "3", IsEnding: true, EndingCode: "bad", EndingTitle: "Bad End"},
		},
		UpdatedAt: now,
	})
	if err != nil || saved.EntryNodeID != "start" || len(saved.Nodes) != 3 {
		t.Fatalf("UpsertGraph failed: %+v err=%v", saved, err)
	}

	got, err := st.GetGraph(ctx, vid)
	if err != nil || got.VideoUUID != vid || len(got.Nodes) != 3 {
		t.Fatalf("GetGraph failed: %+v err=%v", got, err)
	}

	// Unknown ending fails with ErrEndingNotFound.
	if _, err := st.RecordEndingReach(ctx, vid, "u1", "nonexistent", now+100); !errors.Is(err, api.ErrEndingNotFound) {
		t.Fatalf("expected ErrEndingNotFound, got %v", err)
	}

	// First reach increments stats; repeat call from same user is idempotent (no double-count!).
	r1, err := st.RecordEndingReach(ctx, vid, "u1", "good", now+200)
	if err != nil || !r1.NewlyReached || r1.ReachCount != 1 {
		t.Fatalf("first reach unexpected: %+v err=%v", r1, err)
	}
	r2, err := st.RecordEndingReach(ctx, vid, "u1", "good", now+300)
	if err != nil || r2.NewlyReached || r2.ReachCount != 1 {
		t.Fatalf("duplicate reach must be idempotent: %+v err=%v", r2, err)
	}
	if r3, err := st.RecordEndingReach(ctx, vid, "u2", "good", now+400); err != nil || !r3.NewlyReached || r3.ReachCount != 2 {
		t.Fatalf("second user reach failed: %+v err=%v", r3, err)
	}
	if r4, err := st.RecordEndingReach(ctx, vid, "u1", "bad", now+500); err != nil || !r4.NewlyReached || r4.ReachCount != 1 {
		t.Fatalf("second ending reach failed: %+v err=%v", r4, err)
	}

	// Stats aggregate correctly and include viewer's reached endings.
	stats, err := st.GetStats(ctx, vid, "u1")
	if err != nil || stats.TotalReaches != 3 || len(stats.Endings) != 2 {
		t.Fatalf("GetStats unexpected: %+v err=%v", stats, err)
	}
	if !slices.Contains(stats.ViewerReachedEndings, "good") || !slices.Contains(stats.ViewerReachedEndings, "bad") {
		t.Fatalf("viewerReachedEndings mismatch: %v", stats.ViewerReachedEndings)
	}

	// DeleteGraph removes graph.
	if err := st.DeleteGraph(ctx, vid); err != nil {
		t.Fatalf("DeleteGraph: %v", err)
	}
	if _, err := st.GetGraph(ctx, vid); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
