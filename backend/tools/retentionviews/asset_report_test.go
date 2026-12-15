//go:build mongodb

package retentionviews_test

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestAssetReportUsesScopedReadIdentityAndCannotDestroy(t *testing.T) {
	rs := mongotest.StartAuthReplica(t)
	db := rs.Admin.Database("governance")
	ctx := t.Context()
	manyHistoricalSlots(t, db)
	names := []string{
		"media-asset-reservations",
		"media-asset-references",
		"user-infos",
		"feed-groups",
		"videos",
		"removed-videos",
		"video-collections",
		"video-comments",
		"video-subtitles",
		"video-subtitle-submissions",
		"favorites",
		"articles",
		"removed-articles",
		"article-anthologies",
		"circles",
		"circle-posts",
		"removed-circle-posts",
		"cocreate-polls",
		"cocreate-form-submissions",
		"cocreate-form-exports",
		"community-moments",
		"removed-moments",
		"community-topics",
		"promotions-campaigns",
		"qa-questions",
		"qa-answers",
		"storefront-paid-offerings",
		"storefront-mall-skus",
		"storefront-showcase-products",
		"studio-drafts",
		"studio-cover-experiments",
		"studio-watermark-templates",
		"studio-dmca-claims",
		"studio-report-exports",
		"visual-works",
		"removed-visual-works",
		"manga-series",
		"wiki-entries",
		"user-data-exports",
		"video-transcode-jobs",
		"video-renditions",
	}
	now := time.Now().UTC().Add(-time.Hour)
	_, e := db.Collection(names[0]).InsertOne(ctx, bson.M{"status": "issuing-unknown", "createdAt": now, "expiresAt": now, "legacy": private})
	checked(t, e, "seed reservation")
	_, e = db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "test-owner", "avatar": "https://media.invalid/" + private})
	checked(t, e, "seed old profile writer")
	privileges := bson.A{}
	for _, name := range names {
		privileges = append(privileges, bson.M{"resource": bson.M{"db": db.Name(), "collection": name}, "actions": bson.A{"find"}})
	}
	role := "asset-inventory"
	checked(t, db.RunCommand(ctx, bson.D{{Key: "createRole", Value: role}, {Key: "privileges", Value: privileges}, {Key: "roles", Value: bson.A{}}}).Err(), "install exact collection reads")
	user, pwd := "asset-operator", rand.Text()
	checked(t, db.RunCommand(ctx, bson.D{{Key: "createUser", Value: user}, {Key: "pwd", Value: pwd}, {Key: "roles", Value: bson.A{role}}}).Err(), "install restricted inventory reader")
	uri := rs.CredentialURI(db.Name(), user, pwd)
	r := command(t, uri, "assets", 0)
	m := map[string]int64{}
	for _, item := range r.Retention {
		if item.Owner != "assets" {
			t.Fatal("unselected report")
		}
		m[item.View+"/"+item.Class] = item.Count
	}
	if m["profiles/untracked"] != 2 || m["groups/untracked"] != 1 || m["videos/untracked"] != 3 || m["profiles/scanned-slots"] != 132 || m["groups/scanned-slots"] != 131 || m["videos/scanned-slots"] != 262 || m["media-asset-reservations/issuing-unknown"] != 1 || m["media-asset-reservations/oldest-pending-age-seconds"] < 3600 {
		t.Fatal("restricted inventory lost facts", m)
	}
	reader := rs.Client(t, db.Name(), user, pwd).Database(db.Name())
	if _, e := reader.Collection("user-auths").CountDocuments(ctx, bson.M{}); e == nil {
		t.Fatal("asset reader acquired account records")
	}
	for _, name := range names {
		if _, e := reader.Collection(name).DeleteOne(ctx, bson.M{}); e == nil {
			t.Fatal("report identity can delete from", name)
		}
		if _, e := reader.Collection(name).UpdateOne(ctx, bson.M{}, bson.M{"$set": bson.M{"unexpected": true}}); e == nil {
			t.Fatal("report identity can edit", name)
		}
	}
	checked(t, db.RunCommand(ctx, bson.D{{Key: "revokeRolesFromUser", Value: user}, {Key: "roles", Value: bson.A{role}}}).Err(), "revoke report role")
	command(t, uri, "assets", 1)
	n, e := db.Collection(names[0]).CountDocuments(ctx, bson.M{"status": "issuing-unknown", "legacy": private})
	if e != nil || n != 1 {
		t.Fatal("audit or revocation changed the journal")
	}
}

func manyHistoricalSlots(t *testing.T, db *mongo.Database) {
	t.Helper()
	ctx := t.Context()
	var people, groups, videos, parts, refs []any
	known := func(entity, slot, locator string) {
		key := bson.D{{Key: "entity", Value: entity}, {Key: "slot", Value: slot}}
		digest := sha256.Sum256([]byte(locator))
		refs = append(refs, bson.M{"_id": key, "asset": hex.EncodeToString(digest[:]), "source": "historical"})
	}
	for i := range 131 {
		name := fmt.Sprintf("historical-%03d", i)
		people = append(people, bson.M{"_id": int64(i), "UUID": name, "avatar": name})
		groups = append(groups, bson.M{"_id": int64(i), "feedGroupUuid": name, "customCover": name})
		videos = append(videos, bson.M{"_id": int64(i), "videoId": i + 1, "image": name})
		parts = append(parts, bson.M{"link": name})
		if i == 128 {
			continue
		}
		known("profile/"+name, "avatar", name)
		known("group/"+name, "cover", name)
		known(fmt.Sprintf("video/%d", i+1), "cover", name)
		if i != 64 {
			known("video/400", "part/"+strconv.Itoa(i), name)
		}
	}
	for col, rows := range map[string][]any{"user-infos": people, "feed-groups": groups, "videos": videos, "media-asset-references": refs} {
		if _, err := db.Collection(col).InsertMany(ctx, rows); err != nil {
			t.Fatal("seed paged historical uses", col, err)
		}
	}
	if _, err := db.Collection("removed-videos").InsertOne(ctx, bson.M{"videoId": 400, "videoPart": parts}); err != nil {
		t.Fatal(err)
	}
}
