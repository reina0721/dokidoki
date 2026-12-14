package store

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestRepositoryConfigTargetsAndOperations(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.systemupdate", Schema())
	repo := NewRepository(ds)
	ctx := t.Context()

	if _, ok, err := repo.LoadConfig(ctx); err != nil || ok {
		t.Fatalf("initial LoadConfig=(%v,%v)", ok, err)
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	rec := api.SourceRecord{
		NodeID:             "node-uuid-1",
		Mode:               "custom",
		CustomFeedURL:      "https://ota.example.com/v2/feed?tenant=prod",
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
	if err != nil || !ok || got.Channel != "beta" || got.LastSequence != 25 || got.NodeID != "node-uuid-1" {
		t.Fatalf("LoadConfig=(%+v,%v,%v)", got, ok, err)
	}

	// Target CRUD & BatchOrder sorting
	t2 := api.TargetRecord{
		TargetID:       "web-ui",
		DisplayName:    "Web Frontend",
		Component:      "dokidoki-web",
		Driver:         release.DriverRemoteWebhook,
		BatchOrder:     10,
		CurrentVersion: "1.0.0",
		ReloadHint:     "soft_navigation",
		Remote: &api.RemoteWebhookConfig{
			ApplyWebhookURL: "https://deploy.example.com/hook",
			AuthMode:        "hmac_secret",
			HMACSecret:      "super-secret-hmac",
		},
		Hooks: &release.LifecycleHooks{
			ValidateService: &release.HookBinding{
				ScriptID:       "smoke.sh",
				TimeoutSeconds: 30,
				OnFailure:      release.HookFailAbortRollback,
				Env:            map[string]string{"TARGET_ENV": "prod"},
			},
		},
		UpdatedAt: now,
	}
	t1 := api.TargetRecord{
		TargetID:       "primary-server",
		DisplayName:    "Primary Server",
		Component:      "dokidoki-server",
		Driver:         release.DriverManagedDaemon,
		BatchOrder:     0,
		CurrentVersion: "1.0.0",
		ManagedDaemons: []string{"dokidoki", "dokidoki-async-worker"},
		UpdatedAt:      now,
	}
	if err := repo.UpsertTarget(ctx, t2); err != nil {
		t.Fatalf("UpsertTarget t2: %v", err)
	}
	if err := repo.UpsertTarget(ctx, t1); err != nil {
		t.Fatalf("UpsertTarget t1: %v", err)
	}

	targets, err := repo.ListTargets(ctx)
	if err != nil || len(targets) != 2 || targets[0].TargetID != "primary-server" || targets[1].TargetID != "web-ui" {
		t.Fatalf("ListTargets=(%+v,%v)", targets, err)
	}
	if targets[1].Remote == nil || !targets[1].Remote.HasHMACSecret || targets[1].Remote.HMACSecret != "super-secret-hmac" {
		t.Fatalf("expected stored remote HMAC config, got %+v", targets[1].Remote)
	}
	if targets[1].Hooks == nil || targets[1].Hooks.ValidateService == nil || targets[1].Hooks.ValidateService.ScriptID != "smoke.sh" {
		t.Fatalf("expected stored hook binding, got %+v", targets[1].Hooks)
	}
	if deleted, err := repo.DeleteTarget(ctx, "web-ui"); err != nil || !deleted {
		t.Fatalf("DeleteTarget=(%v,%v)", deleted, err)
	}

	// Operations with nested targets & receipts
	op := api.OperationRecord{
		OperationID:    "op-1",
		Action:         "upgrade",
		Channel:        "beta",
		FromVersion:    "1.0.0",
		TargetVersion:  "1.1.0",
		Status:         "handover_restarting",
		CurrentBatch:   0,
		TotalBatches:   1,
		Percent:        60,
		LastReceiptSeq: 1,
		ActorAccountID: "admin-1",
		Targets: []api.TargetProgressSnapshot{
			{
				TargetID:      "primary-server",
				Component:     "dokidoki-server",
				Driver:        release.DriverManagedDaemon,
				BatchIndex:    0,
				FromVersion:   "1.0.0",
				TargetVersion: "1.1.0",
				Phase:         release.ExecPhaseDraining,
				Status:        "handover_restarting",
				Percent:       60,
				UpdatedAt:     now,
			},
		},
		Receipts: []release.PhaseReceipt{
			{
				OperationID: "op-1",
				TargetID:    "primary-server",
				Component:   "dokidoki-server",
				Driver:      release.DriverManagedDaemon,
				Seq:         1,
				Phase:       release.ExecPhaseDraining,
				Status:      release.PhaseStatusRunning,
				Percent:     60,
				Timestamp:   now,
			},
		},
		CreatedAt: now,
	}
	if err := repo.CreateOperation(ctx, op); err != nil {
		t.Fatalf("CreateOperation: %v", err)
	}
	pending, err := repo.ListPendingOperations(ctx)
	if err != nil || len(pending) != 1 || len(pending[0].Receipts) != 1 {
		t.Fatalf("ListPendingOperations=(%+v,%v)", pending, err)
	}
	if err := repo.ReconcilePendingOperations(ctx, "1.1.0", "", "", now.Add(time.Second)); err != nil {
		t.Fatalf("ReconcilePendingOperations: %v", err)
	}
	ops, total, err := repo.ListOperations(ctx, 1, 10)
	if err != nil || total != 1 || len(ops) != 1 || ops[0].Status != "succeeded" || ops[0].CompletedAt == nil {
		t.Fatalf("ListOperations=(%+v,%d,%v)", ops, total, err)
	}
}
