package acceptance_test

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestProfileSubjectPortSeparatesAnonymousLookupFromSessionProof(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	if _, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": "exact", "uid": float64(0), "token": "proof"}); err != nil {
		t.Fatal(err)
	}
	var subjects identity.Accounts = principals.New(t, mongoadapters.Database{DB: db})
	zero := int64(0)
	uuid, uid, err := subjects.ProfileAccount(ctx, identity.Subject{UID: &zero}, "")
	if err != nil || uuid != "exact" || uid != 0 {
		t.Fatal(uuid, uid, err)
	}
	for _, input := range []struct {
		subject identity.Subject
		token   string
	}{{identity.Subject{UUID: "exact"}, "different"}, {identity.Subject{UUID: "exact", UID: &zero}, "proof"}, {identity.Subject{}, "proof"}, {identity.Subject{UUID: "EXACT"}, "proof"}} {
		if _, _, err := subjects.ProfileAccount(ctx, input.subject, input.token); !errors.Is(err, mongo.ErrNoDocuments) {
			t.Fatal(input.subject, err)
		}
	}
}
