package arch_test

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestProfileReaderSurvivesPhysicalRemoval(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 8*time.Minute)
	type account struct {
		ID, Email  string
		UID        int64
		Restricted bool
	}
	type person struct {
		ID, Name string
		UID      int64
	}
	accounts := []account{{"reader", "reader@invalid", 7, true}, {"missing", "m@invalid", 8, false}, {"duplicate", "d@invalid", 9, false}}
	people := []person{{"reader", "Reader", 7}, {"duplicate", "D1", 9}, {"duplicate", "D2", 9}}
	for _, a := range accounts {
		row := bson.M{"UUID": a.ID, "uid": a.UID, "email": a.Email, "roles": bson.A{}}
		if a.Restricted {
			row["restrictionState"] = "muted"
			row["mutedUntil"] = int64(0)
		}
		if _, err := db.Collection("user-auths").InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range people {
		if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": p.ID, "uid": p.UID, "username": p.Name}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Collection("user-settings").InsertOne(ctx, bson.M{"UUID": "reader", "locale": "zh-CN"}); err != nil {
		t.Fatal(err)
	}
	s := readerShape{unit: "profiles", leaf: "identity/profiles",
		native:  []string{"domains.profiles.operations", "domains.profiles.names", "domains.accounts.store", "domains.blocking.relations", "domains.relationships.read", "system.primitives.clock", "domains.assets.store"},
		removed: []string{"persistence.go", "projections.go", "index_maintenance.go", "setup.go", "asset_uses.go", "worker.go", "internal/maintenance"},
		imports: []string{"identity/profiles/internal/store", "identity/accounts/internal/store"},
		cases: []readCase{
			readerCase("me", "ok", 200, `"email":"reader@invalid"`),
			readerCase("me", "expired", 401, "auth.unauthenticated"),
			readerCase("me", "guest", 200, `"email":"m@invalid"`),
			readerCase("me/settings", "ok", 200, `"locale":"zh-CN"`),
			readerCase("me/settings", "expired", 401, "auth.unauthenticated"),
			readerCase("admin/users?uid=9", "ok", 200, `"total":2`),
			readerCase("admin/users?uid=7", "ok", 200, `"total":1`),
			readerCase("admin/users?uid=7&page=2&pageSize=1&sortBy=uid", "ok", 200, `"data":[],"meta":{"page":{"page":2,"pageSize":1,"total":1`),
			readerCase("admin/users/blocked", "ok", 200, "reader@invalid"),
			readerCase("admin/users/blocked", "", 401, "auth.unauthenticated"),
			readerCase("admin/users/blocked", "guest", 403, "auth.forbidden"),
		},
	}
	s.run(t, db.Name(), map[string]any{"Accounts": accounts, "People": people, "Locales": map[string]string{"reader": "zh-CN"}})
}

func TestVideoReaderSurvivesPhysicalRemoval(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 8*time.Minute)
	type clip struct {
		Key, Author, Title string
		ID, UID            int64
		Pending            bool
	}
	clips := []clip{{"clip", "author", "One", 1, 2, false}, {"orphan", "absent", "NoAuthor", 2, 44, false}, {"pending", "author", "Pending", 3, 2, true}}
	for _, v := range clips {
		status := "published"
		if v.Pending {
			status = "pending"
		}
		if _, err := db.Collection("videos").InsertOne(ctx, bson.M{"videoUuid": v.Key, "videoId": v.ID, "uploaderId": v.UID, "uploaderUUID": v.Author, "title": v.Title, "status": status, "pendingReview": v.Pending, "uploadDate": v.ID * 1000, "visibility": "public"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "author", "uid": 2, "username": "Author"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("blocklists").InsertOne(ctx, bson.M{"type": "block", "operatorUUID": "author", "value": "reader"}); err != nil {
		t.Fatal(err)
	}
	s := readerShape{unit: "videos", leaf: "video/videos",
		common:        []string{"platform.readproof.search"},
		extraRemovals: []string{"community/blocking/internal/store/visibility"},
		native:        []string{"platform.readproof.index", "domains.videos.index-intents", "domains.videos.index-preparation", "domains.videos.store", "domains.profiles.public", "domains.blocking.content-policy", "domains.blocking.relations", "domains.relationships.read"},
		removed:       videoViewBindings(),
		imports:       []string{"video/videos/internal/store", "identity/profiles/internal/store", "community/blocking/internal/store/visibility"},
		cases: []readCase{
			readerCase("videos", "", 200, `"total":2`),
			readerCase("videos?authorUid=2", "ok", 200, `"total":1`),
			readerCase("videos/1", "", 200, `"title":"One"`),
			readerCase("videos/1", "ok", 200, `"isBlocked":true`),
			readerCase("videos/3", "", 404, "videos.not_found"),
			readerCase("videos/2", "", 200, `"author":{"uid":44}`),
			readerCase("videos?query=One", "", 200, `"username":"Author"`),
			readerCase("videos?query=NoMatch", "", 200, `"data":[]`),
			readerCase("videos/404", "", 404, "videos.not_found"),
		},
	}
	s.run(t, db.Name(), map[string]any{"Videos": clips, "Users": map[string]string{"author": "Author"}, "Blocks": map[string]string{"author": "reader"}})
}
