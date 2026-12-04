package witness_test

import (
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/libraryfacts"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

func libraryMongo(t *testing.T, db *mongo.Database, a libraryfacts.Request) (s libraryfacts.State) {
	t.Helper()
	ctx := t.Context()
	update := func(c string, filter, change bson.M) {
		t.Helper()
		if _, err := db.Collection(c).UpdateMany(ctx, filter, change); err != nil {
			t.Fatal(err)
		}
	}
	switch a.Op {
	case "break-reference", "allow-reference":
		if err := db.CreateCollection(ctx, "media-asset-references"); err != nil {
			var command mongo.CommandError
			if !errors.As(err, &command) || command.Code != 48 {
				t.Fatal(err)
			}
		}
		filter := bson.M{}
		if a.Op == "break-reference" {
			filter = bson.M{"purpose": bson.M{"$ne": "avatar"}}
		}
		if err := db.RunCommand(ctx, bson.D{{Key: "collMod", Value: "media-asset-references"}, {Key: "validator", Value: filter}}).Err(); err != nil {
			t.Fatal(err)
		}
	case "seed":
		update("user-auths", bson.M{"UUID": "reader"}, bson.M{"$set": bson.M{"userDataBootstrapHint": "hint-reader"}})
		update("rbac-roles", bson.M{"roleName": "community"}, bson.M{"$addToSet": bson.M{"apiPathPermissions": bson.M{"$each": a.Paths}}})
		update("videos", bson.M{"uploaderUUID": "second"}, bson.M{"$set": bson.M{"uploaderId": 3}})
		_, err := db.Collection("video-upvotes").InsertMany(ctx, []any{bson.M{"UUID": "foreign", "uid": 1, "videoId": 9, "invalidFlag": false, "upvoteTime": 14, "editDateTime": 14}, bson.M{"uid": 1, "videoId": 9, "invalidFlag": false, "upvoteTime": 21, "editDateTime": 21}})
		if err != nil {
			t.Fatal(err)
		}
	case "clear-floor":
		if _, err := db.Collection("sequence-values").DeleteOne(ctx, bson.M{"_id": "KVID-9"}); err != nil {
			t.Fatal(err)
		}
	case "rotate":
		update("user-auths", bson.M{"UUID": "reader"}, bson.M{"$set": bson.M{"token": "rotated"}})
	case "state":
		for i, c := range []string{"video-upvotes", "video-downvotes"} {
			cur, err := db.Collection(c).Find(ctx, bson.D{})
			if err != nil {
				t.Fatal(err)
			}
			for cur.Next(ctx) {
				var v struct {
					UUID    string `bson:"UUID"`
					UID     int64  `bson:"uid"`
					Video   int64  `bson:"videoId"`
					Up      int64  `bson:"upvoteTime"`
					Down    int64  `bson:"downvoteTime"`
					Edited  int64  `bson:"editDateTime"`
					Invalid bool   `bson:"invalidFlag"`
				}
				if err := cur.Decode(&v); err != nil {
					t.Fatal(err)
				}
				s.Votes = append(s.Votes, libraryfacts.Vote{UUID: v.UUID, UID: v.UID, Video: v.Video, Voted: v.Up + v.Down, Down: i == 1, Edited: v.Edited, Invalid: v.Invalid})
			}
			if err := cur.Err(); err != nil {
				t.Fatal(err)
			}
			cur.Close(ctx)
		}
		for c, n := range map[string]*int64{"video-comments": &s.Comments, "removed-video-comments": &s.Removed, "video-comment-upvotes": &s.Ballots, "danmakus": &s.Danmaku, "favorites": &s.Favorites, "browsing-histories": &s.Histories, "video-tags": &s.Tags, "media-asset-references": &s.References, "media-asset-reservations": &s.Reservations} {
			var err error
			*n, err = db.Collection(c).CountDocuments(ctx, bson.D{})
			if err != nil {
				t.Fatal(err)
			}
		}
		find := func(c string, f bson.M, out any) bool {
			t.Helper()
			err := db.Collection(c).FindOne(ctx, f).Decode(out)
			if errors.Is(err, mongo.ErrNoDocuments) {
				return false
			}
			if err != nil {
				t.Fatal(err)
			}
			return true
		}
		var u struct{ Avatar string }
		find("user-infos", bson.M{"UUID": "reader"}, &u)
		s.Avatar = u.Avatar
		var ref struct{ Asset string }
		find("media-asset-references", bson.M{"_id.slot": "avatar", "owner": "1"}, &ref)
		s.Asset = ref.Asset
		var h struct {
			ID     bson.ObjectID `bson:"_id"`
			Anchor any           `bson:"anchor"`
		}
		if find("browsing-histories", bson.M{"UUID": "reader", "category": "video", "id": "9"}, &h) {
			s.HistoryID = h.ID.Hex()
			raw, err := json.Marshal(h.Anchor)
			if err != nil {
				t.Fatal(err)
			}
			s.Anchor = string(raw)
		}
		var f struct {
			Value int64 `bson:"sequenceValue"`
		}
		find("sequence-values", bson.M{"_id": "KVID-9"}, &f)
		s.Floors = f.Value
	default:
		t.Fatal("unknown library operation", a.Op)
	}
	return
}
