package witness_test

import (
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/communityfacts"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

func communityMongo(t *testing.T, db *mongo.Database, a communityfacts.Request) (s communityfacts.State) {
	t.Helper()
	ctx := t.Context()
	insert := func(c string, row bson.M) {
		t.Helper()
		if _, err := db.Collection(c).InsertOne(ctx, row); err != nil {
			t.Fatal(a.Op, err)
		}
	}
	update := func(c string, q, set bson.M) {
		t.Helper()
		r, err := db.Collection(c).UpdateOne(ctx, q, bson.M{"$set": set})
		if err != nil || r.MatchedCount != 1 {
			t.Fatal(a.Op, err)
		}
	}
	switch a.Op {
	case "seed", "seed-identities":
		insert("rbac-roles", bson.M{"roleUuid": "community-role", "roleName": "community", "apiPathPermissions": a.Paths})
		for i, name := range []string{"reader", "orphan", "second", "guest"} {
			insert("user-auths", bson.M{"UUID": name, "uid": i + 1, "token": "session-" + name, "roles": bson.A{"community"}, "email": name + "@example.test", "emailLowerCase": name + "@example.test"})
			if name != "orphan" {
				insert("user-infos", bson.M{"_id": name + "-row", "UUID": name, "uid": i + 1, "username": name})
			}
		}
		insert("user-settings", bson.M{"UUID": "reader", "uid": 1})
		if a.Op == "seed-identities" {
			break
		}
		insert("video-tags", bson.M{"_id": "tag-row", "tagId": 3, "tagName": "topic"})
		for _, v := range []struct {
			key     int
			owner   string
			pending bool
		}{{8, "orphan", false}, {9, "second", false}, {10, "second", true}} {
			insert("videos", bson.M{"_id": fmt.Sprint("v", v.key), "videoId": v.key, "title": fmt.Sprint("title", v.key), "uploaderUUID": v.owner, "pendingReview": v.pending, "uploadDate": 7, "privateSentinel": "private"})
		}
	case "capacity":
		rows := make([]bson.M, 0, communityfacts.CapacityRows)
		for i := 1; i <= communityfacts.CapacityRows; i++ {
			value := communityfacts.CapacityValue(i)
			rows = append(rows, bson.M{"_id": value, "operatorUUID": "reader", "type": "keyword", "value": value, "createDateTime": i})
		}
		if _, err := db.Collection("blocklists").InsertMany(ctx, rows); err != nil {
			t.Fatal(err)
		}
	case "legacy-groups":
		insert("feed-groups", bson.M{"_id": int64(9007199254740993), "feedGroupUuid": "legacy", "feedGroupCreatorUuid": "reader", "customCover": nil, "extra": bson.M{"n": int64(9007199254740993)}})
		big := make([]string, 10000)
		for i := range big {
			big[i] = fmt.Sprintf("member-%d", i)
		}
		insert("feed-groups", bson.M{"_id": "limit", "feedGroupUuid": "saturated", "feedGroupCreatorUuid": "reader", "uuidList": big})
	case "private":
		update("user-settings", bson.M{"UUID": "reader"}, bson.M{"userPrivaryVisibilitiesSetting": bson.A{bson.M{"privaryId": "privacy.follow", "visibilitiesType": "private"}}})
	case "approve":
		update("videos", bson.M{"videoId": 10}, bson.M{"pendingReview": false})
	case "hide":
		update("videos", bson.M{"videoId": 9}, bson.M{"pendingReview": true})
	case "break-reference", "allow-reference":
		filter := bson.M{}
		if a.Op == "break-reference" {
			filter = bson.M{"purpose": bson.M{"$ne": "group-cover"}}
		}
		if err := db.RunCommand(ctx, bson.D{{Key: "collMod", Value: "media-asset-references"}, {Key: "validator", Value: filter}}).Err(); err != nil {
			t.Fatal(err)
		}
	case "state":
		for c, n := range map[string]*int64{"followings": &s.Follows, "unfollowings": &s.Unfollows, "blocklists": &s.Blocks, "unblocklists": &s.Unblocks, "feed-groups": &s.Groups, "media-asset-reservations": &s.Reservations, "media-asset-references": &s.References} {
			count, err := db.Collection(c).CountDocuments(ctx, bson.M{})
			if err != nil {
				t.Fatal(err)
			}
			*n = count
		}
		var g struct {
			ID      string   `bson:"feedGroupUuid"`
			Owner   string   `bson:"feedGroupCreatorUuid"`
			Cover   string   `bson:"customCover"`
			Members []string `bson:"uuidList"`
		}
		err := db.Collection("feed-groups").FindOne(ctx, bson.M{"feedGroupUuid": a.Group}).Decode(&g)
		if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
			t.Fatal(err)
		}
		s.GroupID, s.Cover, s.Members = g.ID, g.Cover, g.Members
		var ref struct{ Asset string }
		err = db.Collection("media-asset-references").FindOne(ctx, bson.M{"_id.entity": "group/" + a.Group, "_id.slot": "cover"}).Decode(&ref)
		if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
			t.Fatal(err)
		}
		s.Asset = ref.Asset
	default:
		t.Fatal("unexpected community operation", a.Op)
	}
	return
}
