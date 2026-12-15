package registration_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/registration"
	accountstore "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

// These narrow test ports exercise the saga compensation and concurrency semantics of Persist.
type datastoreClaims struct {
	registration.Invitations
	ds datastore.Store
}

func (p datastoreClaims) Claim(ctx context.Context, code string, uid int64, uuid string, _ int64) (bool, error) {
	result, err := p.ds.Collection("user-invitation-codes").UpdateOne(
		ctx,
		datastore.And(datastore.Eq("invitationCode", code), datastore.Eq("assignee", nil)),
		datastore.NewMutation().Set("assignee", uid).Set("assigneeUUID", uuid),
		false,
	)
	return err == nil && result.Matched == 1, err
}

func (p datastoreClaims) ReleaseClaim(ctx context.Context, code, uuid string) error {
	_, err := p.ds.Collection("user-invitation-codes").UpdateOne(
		ctx,
		datastore.And(datastore.Eq("invitationCode", code), datastore.Eq("assigneeUUID", uuid)),
		datastore.NewMutation().Unset("assignee", "assigneeUUID"),
		false,
	)
	return err
}

type datastoreProfiles struct {
	registration.Profiles
	ds datastore.Store
}

func (p datastoreProfiles) Seed(ctx context.Context, uuid string, uid int64, name string, _ *string, _ int64) error {
	row := map[string]any{"UUID": uuid, "uid": uid, "username": name}
	if err := p.ds.Collection("user-infos").InsertOne(ctx, row); err != nil {
		return err
	}
	if err := p.ds.Collection("user-settings").InsertOne(ctx, map[string]any{"UUID": uuid, "uid": uid}); err != nil {
		_, _ = p.ds.Collection("user-infos").DeleteOne(ctx, datastore.And(datastore.Eq("UUID", uuid), datastore.Eq("uid", uid)))
		return err
	}
	return nil
}

func TestAccountRegistrationAtomicMongo(t *testing.T) {
	ctx := t.Context()
	auxSchema := datastore.SchemaSpec{
		ID: "accounts.atomicity.aux",
		Collections: []datastore.CollectionSpec{
			{
				Name: "user-invitation-codes",
				Indexes: []datastore.IndexSpec{
					{Name: "invitationCode_1", Keys: []datastore.IndexKey{datastore.AscKey("invitationCode")}, Unique: true},
				},
			},
			{
				Name: "user-infos",
				Indexes: []datastore.IndexSpec{
					{Name: "username_1", Keys: []datastore.IndexKey{datastore.AscKey("username")}, Unique: true},
				},
			},
			{
				Name: "user-settings",
				Indexes: []datastore.IndexSpec{
					{Name: "UUID_1", Keys: []datastore.IndexKey{datastore.AscKey("UUID")}, Unique: true},
				},
			},
		},
	}
	ds := datastoretest.NewStore(t, "domains.accounts", accountstore.Schema(), auxSchema)
	claims := datastoreClaims{ds: ds}
	profiles := datastoreProfiles{ds: ds}
	acctStore := accountstore.New(ds)
	reg := registration.Accounts{Store: acctStore, Invitations: claims, Profiles: profiles}
	const invitations = "user-invitation-codes"
	const code = "KIRA-C001-D002"
	if err := ds.Collection(invitations).InsertOne(ctx, map[string]any{"invitationCode": code, "disabled": false}); err != nil {
		t.Fatal(err)
	}
	if err := ds.Collection("user-infos").InsertOne(ctx, map[string]any{"username": "taken", "uid": int64(100), "UUID": "prior"}); err != nil {
		t.Fatal(err)
	}
	account := func(name string) api.Credentials {
		return api.Credentials{UUID: name, Email: name + "@example.test", EmailLower: name + "@example.test", Token: name + "-token", Roles: []string{"user"}, Factor: "none"}
	}
	if _, _, err := reg.Persist(ctx, account("rolledback"), "taken", nil, code, "", 1000); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("expected duplicate profile error, got %v", err)
	}
	checkCount := func(name string, filter datastore.Filter, want int64) {
		t.Helper()
		got, err := ds.Collection(name).Count(ctx, filter)
		if err != nil || got != want {
			t.Fatalf("%s count %d, want %d; error %v", name, got, want, err)
		}
	}
	checkCount("user-auths", datastore.All(), 0)
	checkCount(invitations, datastore.And(datastore.Eq("invitationCode", code), datastore.Eq("assignee", nil)), 1)
	checkCount("user-infos", datastore.Eq("username", "taken"), 1)
	checkCount("user-settings", datastore.All(), 0)

	// A conflict on the last write must also undo the new profile, account,
	// and invitation claim via saga compensation, while preserving the prior settings.
	if err := ds.Collection("user-settings").InsertOne(ctx, map[string]any{"uid": int64(99), "UUID": "reserved-settings"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := reg.Persist(ctx, account("reserved-settings"), "new-profile", nil, code, "", 1000); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("expected settings conflict on the final write, got %v", err)
	}
	checkCount("user-auths", datastore.All(), 0)
	checkCount("user-infos", datastore.Eq("username", "new-profile"), 0)
	checkCount("user-settings", datastore.And(datastore.Eq("uid", int64(99)), datastore.Eq("UUID", "reserved-settings")), 1)
	checkCount(invitations, datastore.And(datastore.Eq("invitationCode", code), datastore.Eq("assignee", nil)), 1)
	// Ensure monotonic UID sequence starts from 100 before concurrent contender test.
	if _, err := ds.EnsureSequenceAtLeast(ctx, "user", 100); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	errorsOut := make(chan error, 2)
	for _, name := range []string{"member-a", "member-b"} {
		group.Add(1)
		go func() {
			defer group.Done()
			_, _, err := reg.Persist(ctx, account(name), name, nil, code, "", 1000)
			errorsOut <- err
		}()
	}
	group.Wait()
	close(errorsOut)
	success := 0
	for err := range errorsOut {
		if err == nil {
			success++
		} else if !errors.Is(err, registration.ErrInvitationUnavailable) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("registered %d accounts with one invitation", success)
	}
	checkCount("user-auths", datastore.All(), 1)
	checkCount("user-infos", datastore.In("username", []string{"member-a", "member-b"}), 1)
	checkCount("user-settings", datastore.In("UUID", []string{"member-a", "member-b"}), 1)
	checkCount(invitations, datastore.And(datastore.Eq("invitationCode", code), datastore.Ne("assignee", nil)), 1)
}

func TestStaleBootstrapCrashSelfHealsOnRetry(t *testing.T) {
	ctx := t.Context()
	auxSchema := datastore.SchemaSpec{
		ID: "accounts.atomicity.selfheal",
		Collections: []datastore.CollectionSpec{
			{
				Name: "user-invitation-codes",
				Indexes: []datastore.IndexSpec{
					{Name: "invitationCode_1", Keys: []datastore.IndexKey{datastore.AscKey("invitationCode")}, Unique: true},
				},
			},
			{
				Name: "user-infos",
				Indexes: []datastore.IndexSpec{
					{Name: "username_1", Keys: []datastore.IndexKey{datastore.AscKey("username")}, Unique: true},
				},
			},
			{
				Name: "user-settings",
				Indexes: []datastore.IndexSpec{
					{Name: "UUID_1", Keys: []datastore.IndexKey{datastore.AscKey("UUID")}, Unique: true},
				},
			},
		},
	}
	ds := datastoretest.NewStore(t, "domains.accounts", accountstore.Schema(), auxSchema)
	claims := datastoreClaims{ds: ds}
	profiles := datastoreProfiles{ds: ds}
	acctStore := accountstore.New(ds)
	reg := registration.Accounts{Store: acctStore, Invitations: claims, Profiles: profiles}

	const code = "KIRA-CRASH-0001"
	staleUID := int64(501)
	// Simulate a mid-flight process crash after Step 1 (provisional account inserted)
	// and Step 2 (invitation claimed), before Step 3/4 (profile seeded & bootstrap finalized).
	if err := ds.Collection("user-auths").InsertOne(ctx, map[string]any{
		"UUID":                  "crashed-uuid",
		"uid":                   staleUID,
		"email":                 "retry@example.test",
		"emailLowerCase":        "retry@example.test",
		"token":                 "crashed-token",
		"userDataBootstrapHint": "bootstrap:" + code,
		"roles":                 []string{"user"},
		"authenticatorType":     "none",
		"userCreateDateTime":    int64(1_000_000),
	}); err != nil {
		t.Fatal(err)
	}
	if err := ds.Collection("user-invitation-codes").InsertOne(ctx, map[string]any{
		"invitationCode": code,
		"disabled":       false,
		"assignee":       staleUID,
		"assigneeUUID":   "crashed-uuid",
	}); err != nil {
		t.Fatal(err)
	}

	// Unfinalized provisional account must NOT be resolvable for login.
	if _, err := acctStore.ByEmail(ctx, "retry@example.test"); err == nil {
		t.Fatal("expected provisional bootstrap account to be hidden from ByEmail login")
	}

	// Retrying after the 30s stale bootstrap window automatically releases the claimed invitation,
	// deletes the zombie account row, and completes registration cleanly.
	retryNow := int64(1_000_000 + 60_000)
	uid, sid, err := reg.Persist(ctx, api.Credentials{
		UUID:       "recovered-uuid",
		Email:      "retry@example.test",
		EmailLower: "retry@example.test",
		Token:      "recovered-token",
		Roles:      []string{"user"},
		Factor:     "none",
		Created:    retryNow,
	}, "recovered-user", nil, code, "test-agent", retryNow+3600_000)
	if err != nil || uid <= 0 || sid == "" {
		t.Fatalf("expected retry after crash to self-heal and succeed, got uid=%d sid=%q err=%v", uid, sid, err)
	}
	cred, err := acctStore.ByEmail(ctx, "retry@example.test")
	if err != nil || cred.UUID != "recovered-uuid" || cred.Hint != "" {
		t.Fatalf("expected finalized recovered account, got cred=%+v err=%v", cred, err)
	}
}
