package mongo_test

import (
	"encoding/json"
	"testing"

	feedmongo "github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestReaderExposesNullAndMissingHistoricalFieldsSeparately(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "u", "username": "name"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("videos").InsertOne(ctx, bson.M{"uploaderUUID": "u", "videoId": int64(9007199254740993), "image": nil, "pendingReview": false}); err != nil {
		t.Fatal(err)
	}
	adapter := mongoadapters.ForDatabase(db)
	if err := adapter.EnsureBooleanReadProjection(ctx, db, "video_feed_public_v1", "videos", "pendingReview", false, "_id", "uploaderUUID", "videoId", "image"); err != nil {
		t.Fatal(err)
	}
	if err := adapter.EnsureReadProjection(ctx, db, "profile_community_v1", "user-infos", "UUID", "username", "userNickname"); err != nil {
		t.Fatal(err)
	}
	var reader api.Reader
	reader, err := feedmongo.Bind(feedmongo.Inputs{Database: adapter, Videos: testViews{}, Profiles: testViews{}})
	if err != nil {
		t.Fatal(err)
	}
	page, err := reader.Page(ctx, []string{"u"}, 1, 10)
	if err != nil || page.Count != 1 || len(page.Cards) != 1 {
		t.Fatal(page, err)
	}
	card := page.Cards[0]
	if card.Description != nil || card.Image == nil {
		t.Fatalf("missing and null: %+v", card)
	}
	for _, tc := range []struct {
		field json.Marshaler
		want  string
	}{{card.Image, "null"}, {card.VideoID, "9007199254740993"}, {card.Uploader, `"name"`}} {
		raw, err := tc.field.MarshalJSON()
		if err != nil || string(raw) != tc.want {
			t.Fatalf("field %q, %v; want %s", raw, err, tc.want)
		}
	}
}
