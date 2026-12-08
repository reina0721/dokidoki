package store

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/control"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestRepositoryConfigAndOperations(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.systemupdate", Schema())
	repo := NewRepository(ds)
	ctx := t.Context()

	if _, ok, err := repo.LoadConfig(ctx); err != nil || ok {
		t.Fatalf("initial LoadConfig=(%v,%v)", ok, err)
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	rec := control.SourceRecord{
		Mode:               "official",
		Channel:            "stable",
		AuthMode:           "none",
		LastSequence:       10,
		UpdatedByAccountID: "admin-1",
		UpdatedAt:          now,
	}
	if err := repo.SaveConfig(ctx, rec); err != nil {
		t.Fatalf("SaveConfig initial: %v", err)
	}
	rec.Channel = "beta"
	if err := repo.SaveConfig(ctx, rec); err != nil {
		t.Fatalf("SaveConfig update: %v", err)
	}
	if err := repo.AdvanceSequenceWatermark(ctx, 25); err != nil {
		t.Fatalf("AdvanceSequenceWatermark up: %v", err)
	}
	if err := repo.AdvanceSequenceWatermark(ctx, 15); err != nil {
		t.Fatalf("AdvanceSequenceWatermark lower: %v", err)
	}
	got, ok, err := repo.LoadConfig(ctx)
	if err != nil || !ok || got.Channel != "beta" || got.LastSequence != 25 {
		t.Fatalf("LoadConfig=(%+v,%v,%v)", got, ok, err)
	}

	if err := repo.CreateOperation(ctx, control.OperationRecord{
		OperationID:    "op-1",
		Action:         "switch",
		FromVersion:    "1.0.0",
		TargetVersion:  "1.1.0",
		Status:         "switching",
		ActorAccountID: "admin-1",
		CreatedAt:      now,
	}); err != nil {
		t.Fatalf("CreateOperation: %v", err)
	}
	if err := repo.ReconcilePendingOperations(ctx, "1.1.0", "", "", now.Add(time.Second)); err != nil {
		t.Fatalf("ReconcilePendingOperations: %v", err)
	}
	ops, total, err := repo.ListOperations(ctx, 1, 10)
	if err != nil || total != 1 || len(ops) != 1 || ops[0].Status != "succeeded" || ops[0].CompletedAt == nil {
		t.Fatalf("ListOperations=(%+v,%d,%v)", ops, total, err)
	}
}
