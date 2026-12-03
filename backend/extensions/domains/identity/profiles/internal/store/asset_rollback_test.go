package store

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type failReference struct {
	err         error
	sameSession bool
}

func (f *failReference) Attach(ctx context.Context, _, _, _, _, _ string) error {
	session := mongo.SessionFromContext(ctx)
	f.sameSession = session != nil && session.TransactionRunning()
	return f.err
}

func TestProfileReferenceFailureAbortsVisibleUpdate(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	adapter := mongoadapters.ForDatabase(db)
	_, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "actor", "uid": int64(17), "avatar": "old", "username": "old"})
	if err != nil {
		t.Fatal(err)
	}
	failure := &failReference{err: errors.New("injected reference store failure")}
	p := Profiles{Database: adapter, Adapter: adapter, Tx: adapter, References: failure}
	got, err := p.SaveUpdatedProfile(ctx, "actor", 17, profile.Fields{"avatar": "new", "username": "new"})
	if !errors.Is(err, failure.err) || got != nil || !failure.sameSession {
		t.Fatal("uncommitted command projected success", got, err)
	}
	n, err := db.Collection("user-infos").CountDocuments(ctx, bson.M{"UUID": "actor", "uid": int64(17), "avatar": "old", "username": "old"})
	if err != nil || n != 1 {
		t.Fatal("failed reference changed the original profile", n, err)
	}
}
