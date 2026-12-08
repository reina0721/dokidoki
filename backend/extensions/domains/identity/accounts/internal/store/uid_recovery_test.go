package store

import (
	"context"
	ds "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"testing"
)

func TestUIDRecoveryFromRestoredRecords(t *testing.T) {
	spec := Schema()
	st := datastoretest.NewStore(t, "domains.accounts", spec)
	if err := st.Collection("user-auths").InsertOne(t.Context(), ds.Document{"uid": int64(31), "UUID": "restored"}); err != nil {
		t.Fatal(err)
	}
	if spec.Seed == nil {
		t.Fatal("missing UID recovery")
	}
	if err := spec.Seed(t.Context(), st); err != nil {
		t.Fatal(err)
	}
	if err := st.WithinTx(t.Context(), func(ctx context.Context) error {
		n, err := New(st).NextUID(ctx)
		if n != 32 {
			t.Errorf("next UID %d", n)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
