package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestMissingAccountIsAProviderNeutralReasonAndRetainsTheNativeCause(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.accounts", store.Schema())
	repo := store.New(ds)
	err := repo.SetRoles(ctx, "missing-uuid", []string{"user"}, 1)
	if !api.IsMissing(err) || !errors.Is(err, datastore.ErrNotFound) {
		t.Fatalf("missing role target lost its reason: %v", err)
	}
	if err = ds.Collection("user-auths").InsertOne(ctx, map[string]any{"uid": int64(42), "UUID": "real-owner", "email": "real@example.test", "emailLowerCase": "real@example.test"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetRoles(ctx, "real-owner", []string{"admin"}, 2); err != nil {
		t.Fatal("valid SetRoles failed:", err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	_, err = repo.ByAccountID(canceled, "real-owner")
	if !errors.Is(err, context.Canceled) || api.IsMissing(err) {
		t.Fatalf("canceled request became an absent account: %v", err)
	}
}
