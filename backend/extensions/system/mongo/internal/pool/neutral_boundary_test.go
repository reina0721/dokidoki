package pool

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestMongoBoundaryOwnsActiveAndCausalContexts(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	_, otherDB := mongotest.MongoDatabase(t, 30*time.Second)
	var local, other, havingSameClient Pool
	local.ready.Store(db)
	other.ready.Store(otherDB)
	havingSameClient.ready.Store(db)
	touched := func(context.Context) error { t.Fatal("invalid transaction ran a callback"); return nil }
	if view, err := local.View(ctx); view != transaction.Public || err != nil {
		t.Fatal(view, err)
	}
	if err := local.RequireJoined(ctx); !errors.Is(err, transaction.ErrNotJoined) {
		t.Fatal(err)
	}
	causal, err := db.Client().StartSession(options.Session().SetCausalConsistency(true))
	if err != nil {
		t.Fatal(err)
	}
	defer causal.EndSession(context.Background())
	idle := mongo.NewSessionContext(ctx, causal)
	if view, err := local.View(idle); view != transaction.Private || err != nil {
		t.Fatal(view, err)
	}
	if _, err := other.View(idle); !errors.Is(err, transaction.ErrForeignOwner) || !errors.Is(err, mongo.ErrWrongClient) {
		t.Fatal("foreign native session", err)
	}
	if err := local.RequireJoined(idle); !errors.Is(err, transaction.ErrNotJoined) {
		t.Fatal(err)
	}

	// SQLite's native transaction handle is intentionally opaque to this package.
	// Its neutral marker is sufficient to reject a foreign transaction or view.
	var sqlOwner transaction.Owner
	for _, v := range []transaction.View{transaction.Private, transaction.Active} {
		foreign, end, err := sqlOwner.Enter(ctx, v)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = local.View(foreign); !errors.Is(err, transaction.ErrForeignOwner) {
			t.Fatal(v, err)
		}
		if err = local.OwnCommit(foreign, touched); !errors.Is(err, transaction.ErrForeignOwner) {
			t.Fatal(v, err)
		}
		if err = local.Within(foreign, touched); !errors.Is(err, transaction.ErrForeignOwner) {
			t.Fatal(v, err)
		}
		end()
	}

	table := db.Collection("boundary")
	if _, err := table.InsertOne(ctx, bson.M{"_id": "seed"}); err != nil {
		t.Fatal(err)
	}
	var ended context.Context
	if err := local.OwnCommit(idle, func(tx context.Context) error {
		ended = tx
		if mongo.SessionFromContext(tx) != causal {
			t.Fatal("new transaction lost native causal session")
		}
		if view, err := local.View(tx); view != transaction.Active || err != nil {
			t.Fatal(view, err)
		}
		if err := local.RequireJoined(tx); err != nil {
			t.Fatal(err)
		}
		if err := local.OwnCommit(tx, touched); !errors.Is(err, transaction.ErrAlreadyJoined) {
			t.Fatal(err)
		}
		for _, p := range []*Pool{&other, &havingSameClient} {
			if err := p.Within(tx, touched); !errors.Is(err, transaction.ErrForeignOwner) {
				t.Fatal(err)
			}
		}
		if _, err := sqlOwner.View(tx); !errors.Is(err, transaction.ErrForeignOwner) {
			t.Fatal(err)
		}
		return local.Within(tx, func(inner context.Context) error {
			if inner != tx {
				t.Fatal("joined transaction changed callback context")
			}
			_, err := table.InsertOne(inner, bson.M{"_id": "committed"})
			return err
		})
	}); err != nil {
		t.Fatal(err)
	}
	if view, err := local.View(idle); view != transaction.Private || err != nil {
		t.Fatal("parent causal view", view, err)
	}
	if _, err := local.View(ended); !errors.Is(err, transaction.ErrScopeEnded) {
		t.Fatal("leaked callback context", err)
	}
	if err := local.Within(ended, touched); !errors.Is(err, transaction.ErrScopeEnded) {
		t.Fatal(err)
	}
	if err := table.FindOne(ctx, bson.M{"_id": "committed"}).Err(); err != nil {
		t.Fatal(err)
	}

	err = local.OwnCommit(ctx, func(tx context.Context) error {
		if _, err := table.InsertOne(tx, bson.M{"_id": "aborted"}); err != nil {
			return err
		}
		return mongo.SessionFromContext(tx).AbortTransaction(tx)
	})
	if !errors.Is(err, transaction.ErrScopeEnded) || errors.Is(err, transaction.ErrCommitUnknown) {
		t.Fatal("aborted callback reported successful or unconfirmed commit", err)
	}
	if err := table.FindOne(ctx, bson.M{"_id": "aborted"}).Err(); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatal(err)
	}
}
