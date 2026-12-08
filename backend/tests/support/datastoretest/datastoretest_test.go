package datastoretest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type itemDoc struct {
	ID    string   `store:"_id,omitempty"`
	Slug  string   `store:"slug"`
	Count int64    `store:"count"`
	Tags  []string `store:"tags,omitempty"`
}

func TestDatastoreHarnessRoundTripAndCrossOwnerFirewall(t *testing.T) {
	schema := datastore.SchemaSpec{
		ID: "test-items",
		Collections: []datastore.CollectionSpec{
			{
				Name: "test-items",
				Indexes: []datastore.IndexSpec{
					{Name: "slug_unique", Keys: []datastore.IndexKey{datastore.AscKey("slug")}, Unique: true},
				},
			},
		},
	}
	scopeA := spi.ConsumerScope{UnitID: "a.store", ManifestID: "domains.a", Group: "test"}
	scopeB := spi.ConsumerScope{UnitID: "b.store", ManifestID: "domains.b", Group: "test"}
	stores := datastoretest.NewStores(t, []spi.ConsumerScope{scopeA, scopeB}, datastoretest.ScopedSchema{Scope: scopeA, Schema: schema})

	storeA := stores["domains.a"]
	storeB := stores["domains.b"]
	ctx := context.Background()

	col := storeA.Collection("test-items")
	if err := col.InsertOne(ctx, itemDoc{Slug: "hello", Count: 10, Tags: []string{"go", "sql"}}); err != nil {
		t.Fatalf("InsertOne: %v", err)
	}
	if err := col.InsertOne(ctx, itemDoc{Slug: "hello", Count: 1}); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("expected ErrDuplicateKey, got %v", err)
	}

	var updated itemDoc
	err := col.FindOneAndUpdate(ctx,
		datastore.Eq("slug", "hello"),
		datastore.NewMutation().Inc("count", 5).AddToSet("tags", "mongo"),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if err != nil || updated.Count != 15 || len(updated.Tags) != 3 {
		t.Fatalf("FindOneAndUpdate: updated=%+v err=%v", updated, err)
	}

	// Cross-owner transaction isolation check.
	err = storeA.WithinTx(ctx, func(txCtx context.Context) error {
		return storeB.Collection("test-items").InsertOne(txCtx, itemDoc{Slug: "cross-tx"})
	})
	if !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
		t.Fatalf("expected ErrCrossOwnerTransaction, got %v", err)
	}
}
