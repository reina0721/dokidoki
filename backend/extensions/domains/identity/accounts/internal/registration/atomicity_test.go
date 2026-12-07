package registration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/registration"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// These narrow test ports exercise the transaction context supplied by Persist.
// The full-site test covers the real invitation and profile implementations.
type transactionClaims struct {
	registration.Invitations
	db *mongo.Database
}

func (p transactionClaims) Claim(ctx context.Context, code string, uid int64, uuid string, now int64) (bool, error) {
	result, err := p.db.Collection("user-invitation-codes").UpdateOne(ctx, bson.M{"invitationCode": code, "assignee": nil}, bson.M{"$set": bson.M{"assignee": uid, "assigneeUUID": uuid}})
	return err == nil && result.MatchedCount == 1, err
}

func (p transactionClaims) ReleaseClaim(ctx context.Context, code, uuid string) error {
	_, err := p.db.Collection("user-invitation-codes").UpdateOne(ctx, bson.M{"invitationCode": code, "assigneeUUID": uuid}, bson.M{"$unset": bson.M{"assignee": "", "assigneeUUID": ""}})
	return err
}

type transactionProfiles struct {
	registration.Profiles
	db *mongo.Database
}

func (p transactionProfiles) Seed(ctx context.Context, uuid string, uid int64, name string, _ *string, _ int64) error {
	row := bson.M{"UUID": uuid, "uid": uid, "username": name}
	if _, err := p.db.Collection("user-infos").InsertOne(ctx, row); err != nil {
		return err
	}
	if _, err := p.db.Collection("user-settings").InsertOne(ctx, bson.M{"UUID": uuid, "uid": uid}); err != nil {
		_, _ = p.db.Collection("user-infos").DeleteOne(ctx, bson.M{"UUID": uuid, "uid": uid})
		return err
	}
	return nil
}

func TestAccountRegistrationAtomicMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	fixtures.Start(t, "dev", db)
	native := mongoadapters.Database{DB: db}
	claims := transactionClaims{db: db}
	profiles := transactionProfiles{db: db}
	store := registration.Accounts{Tx: native, Store: principals.New(t, native).CredentialStore, Invitations: claims, Profiles: profiles}
	const invitations = "user-invitation-codes"
	const code = "KIRA-C001-D002"
	if _, err := db.Collection(invitations).InsertOne(ctx, bson.M{"invitationCode": code, "disabled": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"username": "taken", "uid": 100, "UUID": "prior"}); err != nil {
		t.Fatal(err)
	}
	account := func(name string) api.Credentials {
		return api.Credentials{UUID: name, Email: name + "@example.test", EmailLower: name + "@example.test", Token: name + "-token", Roles: []string{"user"}, Factor: "none"}
	}
	if _, _, err := store.Persist(ctx, account("rolledback"), "taken", nil, code, "", 1000); !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("expected duplicate profile error, got %v", err)
	}
	checkCount := func(name string, filter bson.M, want int64) {
		t.Helper()
		got, err := db.Collection(name).CountDocuments(ctx, filter)
		if err != nil || got != want {
			t.Fatalf("%s count %d, want %d; error %v", name, got, want, err)
		}
	}
	checkCount("user-auths", bson.M{}, 0)
	checkCount(invitations, bson.M{"invitationCode": code, "assignee": nil}, 1)
	checkCount("user-infos", bson.M{"username": "taken"}, 1)
	checkCount("user-settings", bson.M{}, 0)

	// A conflict on the last write must also undo the new profile, account,
	// and invitation claim via saga compensation, while preserving the prior settings.
	if _, err := db.Collection("user-settings").InsertOne(ctx, bson.M{"uid": 99, "UUID": "reserved-settings"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Persist(ctx, account("reserved-settings"), "new-profile", nil, code, "", 1000); !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("expected settings conflict on the final write, got %v", err)
	}
	checkCount("user-auths", bson.M{}, 0)
	checkCount("user-infos", bson.M{"username": "new-profile"}, 0)
	checkCount("user-settings", bson.M{"uid": 99, "UUID": "reserved-settings"}, 1)
	checkCount(invitations, bson.M{"invitationCode": code, "assignee": nil}, 1)
	// Ensure monotonic UID sequence starts from 100 before concurrent contender test.
	if _, err := db.Collection("sequence-values").UpdateOne(ctx, bson.M{"_id": "user"}, bson.M{"$set": bson.M{"sequenceValue": 100}}); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	errorsOut := make(chan error, 2)
	for _, name := range []string{"member-a", "member-b"} {
		group.Add(1)
		go func() {
			defer group.Done()
			_, _, err := store.Persist(ctx, account(name), name, nil, code, "", 1000)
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
	checkCount("user-auths", bson.M{}, 1)
	checkCount("user-infos", bson.M{"username": bson.M{"$in": bson.A{"member-a", "member-b"}}}, 1)
	checkCount("user-settings", bson.M{"UUID": bson.M{"$in": bson.A{"member-a", "member-b"}}}, 1)
	checkCount(invitations, bson.M{"invitationCode": code, "assignee": bson.M{"$ne": nil}}, 1)
}
