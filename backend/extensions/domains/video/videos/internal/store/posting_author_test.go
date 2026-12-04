package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestPostingAuthorUsesUnrestrictedNumericID(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 20*time.Second)
	if _, err := db.Collection("videos").InsertOne(ctx, bson.M{"videoId": float64(12.5), "uploaderUUID": "author", "pendingReview": true}); err != nil {
		t.Fatal(err)
	}
	s := Authors{DB: mongoadapters.ForDatabase(db).Connection()}
	if owner, err := s.PostingAuthor(ctx, 12.5); owner != "author" || err != nil {
		t.Fatalf("pending author %q %v", owner, err)
	}
	if _, err := s.PostingAuthor(ctx, 12); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("missing %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.PostingAuthor(canceled, 12.5); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation %v", err)
	}
}
