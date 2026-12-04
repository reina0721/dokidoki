package mongo_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	videos "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type exports struct{}

func (exports) VideoTagPayloadSourceV1() string { return "fixture_tag" }

func (exports) VideoDetailSourceV1() string   { return "fixture_profiles" }
func (exports) VideoAuthorSourceV1() string   { return "fixture_profiles" }
func (exports) IncomingBlockSourceV1() string { return "fixture_incoming" }
func TestViewsReportMissingAuthorAndCanceledDetail(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	source := mongoadapters.ForDatabase(db)
	var views api.Views
	views, err := videos.RegisterRead(videos.ReadInputs{Database: source, Documents: source, Profiles: exports{}, Incoming: exports{}, TagPayload: exports{}})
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

func TestVideoTagRouteKeepsUnknownLegacyAuthorWire(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	a := mongoadapters.ForDatabase(db)
	if e := a.EnsureLegacyPayload(ctx, db, "fixture_tag", "owner_records", "uid"); e != nil {
		t.Fatal(e)
	}
	if e := a.EnsureReadProjection(ctx, db, "fixture_profiles", "owner_records", "_id", "uid", "UUID", "username"); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Collection("owner_records").InsertOne(ctx, bson.M{"_id": "profile", "uid": int64(7), "UUID": "u", "username": "owner", "olderUnlistedKey": bson.M{"number": int64(9007199254740993)}}); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Collection("videos").InsertOne(ctx, bson.M{"_id": "video", "videoId": int64(12), "uploaderId": int64(7), "uploaderUUID": "u", "pendingReview": false, "videoTagList": bson.A{bson.M{"tagId": 2}}}); e != nil {
		t.Fatal(e)
	}
	views, e := videos.RegisterRead(videos.ReadInputs{Database: a, Documents: a, Profiles: exports{}, Incoming: exports{}, TagPayload: exports{}})
	if e != nil {
		t.Fatal(e)
	}
	rows, e := views.ByTags(ctx, []float64{2})
	if e != nil || len(rows) != 1 {
		t.Fatal(rows, e)
	}
	raw, e := json.Marshal(rows[0]["uploaderInfo"])
	const want = `{"UUID":"u","_id":"profile","olderUnlistedKey":{"number":9007199254740993},"uid":7,"username":"owner"}`
	if e != nil || string(raw) != want {
		t.Fatal(string(raw), e)
	}
	detail, ok, e := views.FindDetail(ctx, 12)
	if e != nil || !ok {
		t.Fatal(ok, e)
	}
	if _, leaked := detail["uploaderInfo"].(map[string]any)["olderUnlistedKey"]; leaked {
		t.Fatal(detail)
	}
}
