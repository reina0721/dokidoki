package mongo_test

import (
	"context"
	"errors"
	"testing"

	videos "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestViewsReportMissingAuthorAndCanceledDetail(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	source := mongoadapters.ForDatabase(db)
	var views api.Views
	views, err := videos.RegisterRead(videos.ReadInputs{Database: source, Documents: source})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("videos").InsertOne(ctx, bson.M{"videoId": 99, "uploaderUUID": "absent", "pendingReview": false}); err != nil {
		t.Fatal(err)
	}
	if ok, err := views.ExistsResult(ctx, 99); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if row, ok, err := views.FindDetail(ctx, 99); row != nil || ok || err != nil {
		t.Fatal(row, ok, err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if row, ok, err := views.FindDetail(canceled, 99); row != nil || ok || !errors.Is(err, context.Canceled) {
		t.Fatal(row, ok, err)
	}
}
