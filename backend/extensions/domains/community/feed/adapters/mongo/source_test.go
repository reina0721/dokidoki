package mongo_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
)

func TestJoinedFeedReadsBothOwnedExportsInOneCommand(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	conn := mongoadapters.ForDatabase(db)
	if _, e := db.Collection("videos").InsertMany(ctx, []bson.M{
		{"_id": 10, "uploaderUUID": "orphan", "videoId": 10, "uploadDate": 100, "pendingReview": false},
		{"_id": 11, "uploaderUUID": "shown", "videoId": 11, "uploadDate": 10, "pendingReview": false},
		{"_id": 12, "uploaderUUID": "shown", "videoId": 12, "uploadDate": 40, "pendingReview": false},
		{"_id": 13, "uploaderUUID": "shown", "videoId": 13, "uploadDate": 70, "pendingReview": true},
	}); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "shown", "username": "author"}); e != nil {
		t.Fatal(e)
	}
	if e := conn.EnsureBooleanReadProjection(ctx, db, "video_feed_public_v1", "videos", "pendingReview", false, "_id", "videoId", "uploadDate", "uploaderUUID"); e != nil {
		t.Fatal(e)
	}
	if e := conn.EnsureReadProjection(ctx, db, "profile_community_v1", "user-infos", "UUID", "username"); e != nil {
		t.Fatal(e)
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "profile", Value: 2}}).Err(); err != nil {
		t.Fatal(err)
	}
	r, e := mongo.Bind(mongo.Inputs{Database: conn, Videos: testViews{}, Profiles: testViews{}})
	if e != nil {
		t.Fatal(e)
	}
	p, e := r.Page(ctx, []string{"shown", "orphan", "shown"}, 1, 2)
	if e != nil || p.Count != 3 || len(p.Cards) != 1 {
		t.Fatal(p, e)
	}
	raw, e := p.Cards[0].VideoID.MarshalJSON()
	if e != nil || string(raw) != "11" {
		t.Fatal(string(raw), e)
	}
	n, e := db.Collection("system.profile").CountDocuments(ctx, bson.M{"command.aggregate": "video_feed_public_v1", "command.pipeline.1.$facet.rows.0.$lookup.from": "profile_community_v1"})
	if e != nil || n != 1 {
		t.Fatal("page did not use one joined query on both public exports", n, e)
	}
}
