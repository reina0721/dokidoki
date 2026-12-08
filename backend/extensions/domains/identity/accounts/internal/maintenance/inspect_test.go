package maintenance

import (
	"testing"
	"time"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.accounts", store.Schema())
	ins := Inspection(ds)
	if ins.ID != "accounts" || ins.Version != 1 {
		t.Fatalf("unexpected inspection metadata: %+v", ins)
	}
	findings, err := ins.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	seenEmailLowerUnique := false
	for _, f := range findings {
		if f.Class == "collection.missing" || f.Class == "index.missing-definition" || f.Class == "constraint.no-full-unique" {
			t.Fatalf("unexpected missing/drift finding: %+v", f)
		}
		if f.ID == "accounts.email-lower" && f.Class == "constraint.full-unique" && f.Count == 1 {
			seenEmailLowerUnique = true
		}
	}
	if !seenEmailLowerUnique {
		t.Fatalf("missing accounts.email-lower constraint.full-unique finding in %+v", findings)
	}
}

func TestRepairAndRetentionOnDatastore(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.accounts", store.Schema())

	if err := ds.Collection("user-auths").InsertOne(ctx, map[string]any{
		"UUID":                  "acct-1",
		"uid":                   int64(75),
		"email":                 "a@example.test",
		"emailLowerCase":        "a@example.test",
		"token":                 "tok-1",
		"passwordHashHash":      "hash-1",
		"userDataBootstrapHint": "hint-1",
		"passwordHint":          "pw-hint",
		"authenticatorType":     "totp",
	}); err != nil {
		t.Fatal(err)
	}

	rep, err := Repair(ds)
	if err != nil {
		t.Fatalf("Repair: %v", err)
	}
	// Dry-run reports pending=1, changed=0.
	dry, done, err := rep.Step(ctx, port.Checkpoint{Owner: rep.ID, Version: rep.Version}, port.Batch{Limit: 16, Apply: false})
	if err != nil || !done || dry.Checked != 1 || dry.Pending != 1 || dry.Changed != 0 || dry.Invalid != 0 {
		t.Fatalf("dry-run Step = (%+v, %v, %v)", dry, done, err)
	}
	// Apply advances the sequence floor to 75 so the next sequence value is 76.
	applied, done, err := rep.Step(ctx, port.Checkpoint{Owner: rep.ID, Version: rep.Version}, port.Batch{Limit: 16, Apply: true})
	if err != nil || !done || applied.Checked != 1 || applied.Pending != 1 || applied.Changed != 1 {
		t.Fatalf("apply Step = (%+v, %v, %v)", applied, done, err)
	}
	nextUID, err := ds.NextSequence(ctx, "user", 1)
	if err != nil || nextUID != 76 {
		t.Fatalf("NextSequence after repair = (%d, %v), want 76", nextUID, err)
	}

	// Retention counts match the seeded auth row.
	ret := Retention(ds)
	tallies, err := ret.Count(ctx, time.Now().UTC())
	if err != nil {
		t.Fatalf("Retention.Count: %v", err)
	}
	counts := map[string]int64{}
	for _, row := range tallies {
		if row.Group != accountsRetentionGroup || !row.Valid() {
			t.Fatalf("invalid tally: %+v", row)
		}
		counts[row.Class] = row.Count
	}
	for _, want := range []string{"records", "tokenPresent", "passwordDigestPresent", "bootstrapHintPresent", "passwordHintPresent", "factorConfigured"} {
		if counts[want] != 1 {
			t.Fatalf("retention tally %s = %d, want 1", want, counts[want])
		}
	}
}

func TestRepairIsolatesMalformedUIDWithoutAbortingValidSequenceFloor(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.accounts", store.Schema())

	if err := ds.Collection("user-auths").InsertOne(ctx, map[string]any{
		"UUID":           "acct-valid",
		"uid":            int64(75),
		"email":          "valid@example.test",
		"emailLowerCase": "valid@example.test",
	}); err != nil {
		t.Fatal(err)
	}
	if err := ds.Collection("user-auths").InsertOne(ctx, map[string]any{
		"UUID":           "acct-corrupt",
		"uid":            "not-a-number",
		"email":          "corrupt@example.test",
		"emailLowerCase": "corrupt@example.test",
	}); err != nil {
		t.Fatal(err)
	}

	rep, err := Repair(ds)
	if err != nil {
		t.Fatalf("Repair: %v", err)
	}
	applied, done, err := rep.Step(ctx, port.Checkpoint{Owner: rep.ID, Version: rep.Version}, port.Batch{Limit: 16, Apply: true})
	if err != nil || !done {
		t.Fatalf("apply Step = (%+v, %v, %v)", applied, done, err)
	}
	if applied.Invalid != 1 || applied.Pending != 1 || applied.Changed != 1 {
		t.Fatalf("malformed uid aborted valid sequence floor repair: %+v", applied)
	}
	if len(applied.Diagnostics) != 1 || applied.Diagnostics[0].RecordID != "acct-corrupt" || applied.Diagnostics[0].Field != "uid" || applied.Diagnostics[0].Reason != "malformed_uid" {
		t.Fatalf("expected isolated malformed uid diagnostic, got %+v", applied.Diagnostics)
	}
	nextUID, err := ds.NextSequence(ctx, "user", 1)
	if err != nil || nextUID != 76 {
		t.Fatalf("NextSequence after repair with corrupt row = (%d, %v), want 76", nextUID, err)
	}
}
