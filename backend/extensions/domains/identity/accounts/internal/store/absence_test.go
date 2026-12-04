package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestMissingAccountIsAProviderNeutralReasonAndRetainsTheNativeCause(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	native := mongoadapters.ForDatabase(db)
	repo := store.New(native.Connection(), native)
	uid := int64(42)
	valid := api.Subject{UID: &uid}
	err := native.Within(ctx, func(tx context.Context) error { return repo.SetRoles(tx, valid, []string{"user"}, 1) })
	for _, subject := range []api.Subject{{}, valid, {UID: &uid, UUID: "ambiguous"}} {
		_, _, readErr := repo.ProfileAccount(ctx, subject, "")
		if !api.IsMissing(readErr) || !errors.Is(readErr, mongo.ErrNoDocuments) {
			t.Fatal("missing profile subject lost its reason")
		}
	}
	if !api.IsMissing(err) || !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatal("missing role target lost its reason")
	}
	if _, err = db.Collection("user-auths").InsertOne(ctx, bson.M{"uid": uid, "UUID": "real-owner", "token": "valid"}); err != nil {
		t.Fatal(err)
	}
	if _, _, denied := repo.ProfileAccount(ctx, valid, "wrong"); !api.IsMissing(denied) || !errors.Is(denied, mongo.ErrNoDocuments) {
		t.Fatal("token mismatch lost its reason")
	}
	if uuid, found, ok := repo.ProfileAccount(ctx, valid, "valid"); ok != nil || uuid != "real-owner" || found != uid {
		t.Fatal("valid account not resolved", uuid, found, ok)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	_, _, err = repo.ProfileAccount(canceled, valid, "")
	if !errors.Is(err, context.Canceled) || api.IsMissing(err) {
		t.Fatal("canceled request became an absent account")
	}
}
