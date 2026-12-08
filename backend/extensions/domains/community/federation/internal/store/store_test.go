package store

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestFederationStorePartialDIDUniqueAndRoundTrip(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.federation", Schema())
	st := &FederationStore{Store: ds}

	// Multiple actors with empty DID must succeed (did_unique partial index only applies when did > "").
	a1, err := st.UpsertActor(ctx, api.UpsertActorInput{
		AccountID:     "acc-1",
		UID:           101,
		Handle:        "Alice",
		DisplayName:   "Alice",
		Enabled:       true,
		PublicKeyPEM:  "PUB1",
		PrivateKeyPEM: "PRIV1",
		Now:           1000,
	})
	if err != nil || a1.Handle != "Alice" {
		t.Fatalf("UpsertActor a1: %+v err=%v", a1, err)
	}
	if _, err := st.UpsertActor(ctx, api.UpsertActorInput{
		AccountID:     "acc-2",
		UID:           102,
		Handle:        "Bob",
		DisplayName:   "Bob",
		Enabled:       true,
		PublicKeyPEM:  "PUB2",
		PrivateKeyPEM: "PRIV2",
		Now:           1001,
	}); err != nil {
		t.Fatalf("UpsertActor a2 with empty DID failed: %v", err)
	}

	// Duplicate non-empty DID must violate did_unique partial unique index.
	if _, err := st.UpsertActor(ctx, api.UpsertActorInput{
		AccountID:   "acc-1",
		UID:         101,
		Handle:      "Alice",
		DisplayName: "Alice",
		Enabled:     true,
		DID:         "did:plc:alice123",
		Now:         1002,
	}); err != nil {
		t.Fatalf("UpsertActor a1 set DID: %v", err)
	}
	if _, err := st.UpsertActor(ctx, api.UpsertActorInput{
		AccountID:   "acc-2",
		UID:         102,
		Handle:      "Bob",
		DisplayName: "Bob",
		Enabled:     true,
		DID:         "did:plc:alice123",
		Now:         1003,
	}); !errors.Is(err, api.ErrHandleTaken) {
		t.Fatalf("expected ErrHandleTaken on duplicate non-empty DID, got %v", err)
	}

	if err := st.UpsertFollower(ctx, api.FollowerRecord{
		LocalHandle:    "Alice",
		RemoteActorID:  "https://remote.example/users/carol",
		RemoteInboxURL: "https://remote.example/inbox",
		RemoteDomain:   "remote.example",
		Status:         "accepted",
		CreatedAt:      1010,
		UpdatedAt:      1010,
	}); err != nil {
		t.Fatalf("UpsertFollower: %v", err)
	}
	cnt, err := st.CountFollowers(ctx, "ALICE")
	if err != nil || cnt != 1 {
		t.Fatalf("CountFollowers = %d err=%v", cnt, err)
	}

	inserted, err := st.SaveActivity(ctx, api.ActivityRecord{
		ActivityID:   "https://local.example/act/1",
		LocalHandle:  "Alice",
		AccountID:    "acc-1",
		Direction:    api.DirectionOutbound,
		ActivityType: "Create",
		RawPayload:   []byte(`{"type":"Create"}`),
		CreatedAt:    1020,
	})
	if err != nil || !inserted {
		t.Fatalf("SaveActivity #1: inserted=%v err=%v", inserted, err)
	}
	dupInserted, err := st.SaveActivity(ctx, api.ActivityRecord{
		ActivityID:   "https://local.example/act/1",
		LocalHandle:  "Alice",
		AccountID:    "acc-1",
		Direction:    api.DirectionOutbound,
		ActivityType: "Create",
		RawPayload:   []byte(`{"type":"Create"}`),
		CreatedAt:    1020,
	})
	if err != nil || dupInserted {
		t.Fatalf("SaveActivity #2 duplicate: inserted=%v err=%v", dupInserted, err)
	}

	if _, err := st.UpsertDomainPolicy(ctx, api.DomainPolicy{
		Domain:    "Spam.Example",
		Action:    "block",
		Reason:    "spam",
		UpdatedBy: "mod-1",
		UpdatedAt: 1030,
	}); err != nil {
		t.Fatalf("UpsertDomainPolicy: %v", err)
	}
	pol, found, err := st.GetDomainPolicy(ctx, "spam.example")
	if err != nil || !found || pol.Action != "block" {
		t.Fatalf("GetDomainPolicy: %+v found=%v err=%v", pol, found, err)
	}

	bundle, err := st.ExportAccountData(ctx, "acc-1")
	if err != nil || bundle.Actor == nil || len(bundle.Followers) != 1 || len(bundle.Activities) != 1 {
		t.Fatalf("ExportAccountData: %+v err=%v", bundle, err)
	}
	if err := st.CleanupAccountData(ctx, "acc-1"); err != nil {
		t.Fatalf("CleanupAccountData: %v", err)
	}
	after, err := st.ExportAccountData(ctx, "acc-1")
	if err != nil || after.Actor != nil {
		t.Fatalf("expected cleaned up actor, got %+v err=%v", after, err)
	}
}

func TestInboxLegacyReceiptScopeAndDelayedUndo(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.federation", Schema())
	st := &FederationStore{Store: ds}
	const inbox = "https://remote.example/inbox"
	rec := api.ActivityRecord{LocalHandle: "Alice", AccountID: "a", ActivityID: "follow-1", Direction: api.DirectionInbound, ActorURI: "https://remote.example/bob", ActivityType: "Follow"}
	if err := ds.Collection(colActivities).InsertOne(ctx, activityDocument(rec)); err != nil {
		t.Fatal(err)
	}
	apply := func(rec api.ActivityRecord, want bool) {
		t.Helper()
		pending, err := st.ApplyInbox(ctx, rec, inbox)
		if err != nil || pending != want {
			t.Fatalf("apply %+v pending=%v want %v err=%v", rec, pending, want, err)
		}
	}
	rec.LocalHandle = "ALICE"
	apply(rec, false)
	rec.LocalHandle = "Eve"
	rec.AccountID = "e"
	apply(rec, true)
	rec.ActivityID = "follow-2"
	apply(rec, true)
	undo := rec
	undo.ActivityID = "undo-1"
	undo.ActivityType = "Undo"
	undo.ObjectID = "follow-1"
	apply(undo, false)
	followers, err := st.ListFollowers(ctx, "eve", 10)
	if err != nil || len(followers) != 1 || followers[0].FollowID != "follow-2" {
		t.Fatalf("delayed Undo removed a new follow: %+v, %v", followers, err)
	}
	if err := st.CleanupAccountData(ctx, "e"); err != nil {
		t.Fatal(err)
	}
	if n, err := ds.Collection(colInbox).Count(ctx, datastore.All()); err != nil || n != 0 {
		t.Fatalf("inbox count after cleanup=%d, %v", n, err)
	}
}

func TestMarkAcceptQueuedRequiresStore(t *testing.T) {
	st := &FederationStore{}
	if err := st.MarkAcceptQueued(t.Context(), api.ActivityRecord{LocalHandle: "alice", ActivityID: "f-1"}); err == nil {
		t.Fatal("expected error when store is nil")
	}
}
