package store

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/gc"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestLateIssueReplayAndConcurrentBusinessRollbackAreNonDestructive(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.assets", Schema())
	callerDS := datastoretest.NewStore(t, "domains.profiles")
	s := New(ds)
	now := time.Now().UTC().Truncate(time.Millisecond)
	const name = "known-generation"
	r := api.Reservation{ID: name, Name: name, Owner: "7", Purpose: "avatar", Created: now.Add(-time.Hour), Expires: now.Add(-time.Minute)}
	if nested := ds.WithinTx(ctx, func(tx context.Context) error { return s.Reserve(tx, r) }); nested == nil {
		t.Fatal("issued in an own uncommitted transaction")
	}
	if nested := callerDS.WithinTx(ctx, func(tx context.Context) error { return s.Reserve(tx, r) }); nested == nil {
		t.Fatal("issued in an outer uncommitted transaction")
	}
	if err := s.Reserve(ctx, r); err != nil {
		t.Fatal(err)
	}
	if err := s.Reserve(ctx, r); err == nil {
		t.Fatal("collision would repeat an upstream creation")
	}
	attach := func(ctx context.Context, who, entity string) error {
		return s.Attach(ctx, who, "avatar", entity, "avatar", name)
	}
	// Decoupled multi-store Attach works directly without requiring a caller transaction.
	if err := attach(ctx, "7", "profile/undo"); err != nil {
		t.Fatalf("decoupled attach failed: %v", err)
	}
	// Explicit compensation removes the detached reference cleanly.
	if err := s.Detach(ctx, "7", "avatar", "profile/undo", "avatar"); err != nil {
		t.Fatalf("compensating detach failed: %v", err)
	}
	// A valid old client may submit before the service has recorded the grant.
	for _, entity := range []string{"profile/1", "profile/2"} {
		if e := attach(ctx, "7", entity); e != nil {
			t.Fatal(e)
		}
	}
	if err := s.Mark(ctx, "profile/2", "approved"); err != nil {
		t.Fatalf("Mark: %v", err)
	}
	if err := s.Finish(ctx, name, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(ctx, name, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(ctx, name, true); err != nil {
		t.Fatal("replayed confirmation", err)
	}
	if err := s.Finish(ctx, name, false); err == nil {
		t.Fatal("late uncertainty rewound an issued reservation")
	}
	if err := s.Finish(ctx, "an-unknown-token", true); err == nil {
		t.Fatal("unsolicited success created an asset")
	}
	for range 2 {
		facts, err := s.Report().Count(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int64{}
		for _, f := range facts {
			got[f.Class] = f.Count
		}
		if got["issued"] != 1 || got["pending"] != 2 || got["past-ticket-expiry"] != 1 || got["approved"] != 1 {
			t.Fatal("wrong expired or shared reference report", got)
		}
	}
	unsettled := "uncertain-ticket"
	if e := s.Reserve(ctx, api.Reservation{ID: unsettled, Owner: "7", Purpose: "avatar", Created: now.Add(-3 * time.Minute)}); e != nil {
		t.Fatal(e)
	}
	if e := s.Finish(ctx, unsettled, false); e != nil {
		t.Fatal(e)
	}
	facts, e := s.Report().Count(ctx, now)
	if e != nil {
		t.Fatal(e)
	}
	var age int64
	for _, f := range facts {
		if f.Class == "oldest-pending-age-seconds" {
			age = f.Count
		}
	}
	if age != 180 {
		t.Fatal("unexpected unresolved age", age)
	}
	// Detaching one of several live uses from a foreign caller transaction cannot reclaim the object.
	if err := callerDS.WithinTx(ctx, func(tx context.Context) error { return s.Detach(tx, "7", "avatar", "profile/1", "avatar") }); err != nil {
		t.Fatal(err)
	}
	n, err := ds.Collection(references).Count(ctx, datastore.All())
	if err != nil || n != 1 {
		t.Fatal("wrong remaining references", n, err)
	}
	var check datastore.Document
	if err = ds.Collection(reservations).FindOne(
		ctx,
		datastore.And(datastore.Eq("status", "issued"), datastore.Eq("generation", int64(1))),
		datastore.FindOneOptions{},
		&check,
	); err != nil {
		t.Fatal("reports or detach destroyed a valid object", err)
	}

	// Verify Inventory untracked detection against composite _id references.
	src := media.Source{
		ID: "profiles",
		Reader: scripted(func(_ context.Context, _ int, visit media.Visit) error {
			return visit(media.Page{
				Offset: 0,
				Uses: []media.Use{
					{Entity: "profile/2", Slot: "avatar", Fingerprint: media.Fingerprint(name)},
					{Entity: "profile/missing", Slot: "avatar", Fingerprint: media.Fingerprint("ghost")},
				},
			})
		}),
	}
	invFacts, err := s.Inventory([]media.Source{src}).Count(ctx, now)
	if err != nil {
		t.Fatalf("Inventory.Count: %v", err)
	}
	var untracked, scanned int64
	for _, f := range invFacts {
		if f.Group == "profiles" && f.Class == "untracked" {
			untracked = f.Count
		}
		if f.Group == "profiles" && f.Class == "scanned-slots" {
			scanned = f.Count
		}
	}
	if untracked != 1 || scanned != 2 {
		t.Fatalf("unexpected inventory counts: untracked=%d scanned=%d", untracked, scanned)
	}

	// Verify orphan GC store operations end-to-end.
	activeRes, err := s.ActiveReservationFingerprints(ctx, now)
	if err != nil || len(activeRes) == 0 {
		t.Fatalf("ActiveReservationFingerprints=%v err=%v", activeRes, err)
	}
	if err := s.UpsertOrphanCandidate(ctx, gc.Candidate{
		ObjectKey:   "orphan/a.png",
		Size:        1024,
		Round:       1,
		FirstSeenAt: now.Add(-48 * time.Hour),
		LastSeenAt:  now,
	}); err != nil {
		t.Fatalf("UpsertOrphanCandidate: %v", err)
	}
	matured, err := s.ListMaturedOrphanCandidates(ctx, now.Add(-24*time.Hour), 10)
	if err != nil || len(matured) != 1 || matured[0].ObjectKey != "orphan/a.png" {
		t.Fatalf("ListMaturedOrphanCandidates=%+v err=%v", matured, err)
	}
	if err := s.AppendOrphanGCLedger(ctx, gc.LedgerEntry{
		ObjectKey:   "orphan/a.png",
		Size:        1024,
		Driver:      "local",
		Action:      "deleted",
		Round:       2,
		FirstSeenAt: now.Add(-48 * time.Hour),
		RecordedAt:  now,
	}); err != nil {
		t.Fatalf("AppendOrphanGCLedger: %v", err)
	}
}
