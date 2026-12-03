package compat_test

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Two independently assembled processes read the same legacy database. A direct
// writer continues to advance revisions after the read feature has rolled back.
func TestPublicDetailRevisionAcrossReplicasAndDirectWriterRollback(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	for _, item := range []struct {
		c   string
		row bson.M
	}{
		{"rbac-roles", bson.M{"roleName": "staff", "apiPathPermissions": bson.A{"/user/adminEditUserInfo", "/user/adminClearUserInfo"}}},
		{"user-auths", bson.M{"UUID": "a", "uid": int64(1), "token": "token-a", "email": "a@example.test", "emailLowerCase": "a@example.test", "roles": bson.A{"staff"}}},
		{"user-auths", bson.M{"UUID": "b", "uid": int64(2), "token": "token-b", "email": "b@example.test", "emailLowerCase": "b@example.test", "roles": bson.A{}}},
		{"user-infos", bson.M{"_publicDetailRevision": int64(1), "UUID": "b", "uid": int64(2), "username": "Before"}},
		{"videos", bson.M{"_id": coldID(41), "_publicDetailRevision": int64(1), "pendingReview": false, "videoId": int64(41), "title": "Public", "uploaderUUID": "b"}},
	} {
		insertContentRow(t, ctx, db, item.c, item.row)
	}
	direct := fixtures.StartWithConfig(t, "dev", db, nil)
	start := func(epoch string) (*fixtures.Server, string) {
		addr := detailMetricsAddr(t)
		return fixtures.StartWithConfig(t, "dev", db, map[string]string{"VIDEO_DETAIL_MODE": "l1", "VIDEO_DETAIL_WRITER_EPOCH": epoch, "TELEMETRY_METRICS_LISTEN": addr}), addr
	}
	a, metricsA := start("one")
	b, metricsB := start("one")
	check := func(sites []*fixtures.Server, need string) {
		t.Helper()
		expected := requestContent(t, direct, "GET", "/video?videoId=41", "", "", "", nil)
		if !strings.Contains(expected.body, need) || strings.Contains(expected.body, "_publicDetailRevision") {
			t.Fatal(expected.body)
		}
		for _, site := range sites {
			actual := requestContent(t, site, "GET", "/video?videoId=41", "", "", "", nil)
			assertContentWire(t, actual, 200, expected.body, http.Header{"Cache-Control": {"no-store"}, "Content-Type": {contentJSONType}})
		}
	}
	sites := []*fixtures.Server{a, b}
	check(sites, "Before")
	check(sites, "Before")
	if detailCounters(t, a, metricsA)["hit"] != 1 || detailCounters(t, b, metricsB)["hit"] != 1 {
		t.Fatal("two independent caches did not warm")
	}
	for _, site := range sites {
		self := requestContent(t, site, "GET", "/video?videoId=41", "", "uuid=b;token=token-b", "", nil)
		other := requestContent(t, site, "GET", "/video?videoId=41", "", "uuid=a;token=token-a", "", nil)
		if !strings.Contains(self.body, `"isSelf":true`) || !strings.Contains(other.body, `"isSelf":false`) {
			t.Fatal("public cache crossed viewers", self.body, other.body)
		}
	}
	insertContentRow(t, ctx, db, "blocklists", bson.M{"operatorUUID": "a", "operatorUid": int64(1), "value": "b", "type": "block"})
	denied := requestContent(t, a, "GET", "/video?videoId=41", "", "uuid=a;token=token-a", "", nil)
	self := requestContent(t, b, "GET", "/video?videoId=41", "", "uuid=b;token=token-b", "", nil)
	if !strings.Contains(denied.body, `"isBlocked":true`) || strings.Contains(denied.body, `"title":"Public"`) || !strings.Contains(self.body, `"isSelf":true`) {
		t.Fatal("block was cached across users")
	}
	if _, err := db.Collection("blocklists").DeleteOne(ctx, bson.M{"operatorUUID": "a"}); err != nil {
		t.Fatal(err)
	}
	edit := func(path, body, answer string) {
		t.Helper()
		checkAdminEntity(t, adminEntity(t, direct, "POST", "/user/"+path, body, "uuid=a; uid=1; token=token-a", "no-store"), answer)
	}
	edit("adminEditUserInfo", `{"uid":2,"userInfo":{"username":"Changed","signature":"new"}}`, `{"success":true,"message":"管理员编辑用户信息成功"}`)
	check(sites, "Changed")
	edit("adminClearUserInfo", `{"uid":2}`, `{"success":true,"message":"管理员清空某个用户的信息成功"}`)
	check(sites, `"avatar":""`)
	update := func(c string, filter, change bson.M) {
		t.Helper()
		res, err := db.Collection(c).UpdateOne(ctx, filter, change)
		if err != nil || res.MatchedCount != 1 {
			t.Fatal(c, res, err)
		}
	}
	q := bson.M{"videoId": int64(41)}
	update("videos", q, bson.M{"$set": bson.M{"pendingReview": true}, "$inc": bson.M{"_publicDetailRevision": 1}})
	check(sites, "未获取到视频")
	update("videos", q, bson.M{"$set": bson.M{"pendingReview": false, "title": "New edition"}, "$inc": bson.M{"_publicDetailRevision": 1}})
	check(sites, "New edition")
	if _, err := db.Collection("user-infos").DeleteOne(ctx, bson.M{"UUID": "b"}); err != nil {
		t.Fatal(err)
	}
	check(sites, "未获取到视频")
	insertContentRow(t, ctx, db, "user-infos", bson.M{"_publicDetailRevision": int64(1), "UUID": "b", "uid": int64(2), "username": "Recreated"})
	check(sites, "Recreated")
	update("videos", q, bson.M{"$unset": bson.M{"_publicDetailRevision": ""}})
	check(sites, "New edition")
	update("videos", q, bson.M{"$set": bson.M{"title": "Legacy changed"}})
	check(sites, "Legacy changed")
	if detailCounters(t, a, metricsA)["unversioned"] < 2 {
		t.Fatal("unversioned rows entered L1")
	}
	restored, addr := start("restored-source")
	update("videos", q, bson.M{"$set": bson.M{"_publicDetailRevision": int64(1), "title": "Restored source"}})
	check([]*fixtures.Server{restored}, "Restored source")
	stats := detailCounters(t, restored, addr)
	if stats["hit"] != 0 || stats["load"] != 1 {
		t.Fatal("restore inherited another cache", stats)
	}
}

func TestUnfencedFleetReadsUnversionedWriterEditsOnEveryRequest(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	addr := detailMetricsAddr(t)
	a := fixtures.StartWithConfig(t, "dev", db, map[string]string{"VIDEO_DETAIL_MODE": "l1", "TELEMETRY_METRICS_LISTEN": addr})
	insertContentRow(t, ctx, db, "user-infos", bson.M{"_publicDetailRevision": int64(1), "UUID": "u", "uid": 1, "username": "Old"})
	insertContentRow(t, ctx, db, "videos", bson.M{"_publicDetailRevision": int64(1), "videoId": 41, "uploaderUUID": "u", "pendingReview": false})
	visit := func(want string) {
		t.Helper()
		got := requestContent(t, a, "GET", "/video?videoId=41", "", "", "", nil)
		if got.status != 200 || !strings.Contains(got.body, want) {
			t.Fatal(got.body)
		}
	}
	visit("Old")
	if _, err := db.Collection("user-infos").UpdateOne(ctx, bson.M{"UUID": "u"}, bson.M{"$set": bson.M{"username": "Legacy writer"}}); err != nil {
		t.Fatal(err)
	}
	visit("Legacy writer")
	stats := detailCounters(t, a, addr)
	if stats["load"] != 0 || stats["hit"] != 0 {
		t.Fatal("mixed-version fleet shared a version", stats)
	}
}

func TestShadowComparesRealPublicProjectionOutsidePersonalResponses(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	addr := detailMetricsAddr(t)
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"VIDEO_DETAIL_MODE": "shadow", "VIDEO_DETAIL_WRITER_EPOCH": "test", "TELEMETRY_METRICS_LISTEN": addr})
	insertContentRow(t, ctx, db, "videos", bson.M{"videoId": 41, "pendingReview": false, "uploaderUUID": "a", "title": "music", "_publicDetailRevision": 1})
	insertContentRow(t, ctx, db, "user-infos", bson.M{"UUID": "a", "username": "Owner", "_publicDetailRevision": 1})
	get := func(title string) {
		t.Helper()
		r := requestContent(t, site, "GET", "/video?videoId=41", "", "", "", nil)
		if r.status != 200 || !strings.Contains(r.body, "Owner") || !strings.Contains(r.body, title) {
			t.Fatal(r.body)
		}
	}
	awaitShadow := func(outcome string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			m := detailCounters(t, site, addr)
			if m[outcome] > 0 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal(outcome, m)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	get("music")
	awaitShadow("shadow_equal")
	// Simulate a misdeclared, unfenced older writer. Strict HTTP continues to
	// return the current projection and the comparison identifies the mismatch.
	if _, err := db.Collection("videos").UpdateOne(ctx, bson.M{"videoId": 41}, bson.M{"$set": bson.M{"title": "renamed"}}); err != nil {
		t.Fatal(err)
	}
	get("renamed")
	awaitShadow("shadow_different")
}
