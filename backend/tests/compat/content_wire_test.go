package compat_test

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const contentJSONType = "application/json; charset=utf-8"
const contentOrigin = "https://reader.example"

type contentWire struct {
	status int
	header http.Header
	body   string
}

func requestContent(t *testing.T, site *fixtures.Server, method, path, body, cookie, origin string, extra http.Header) contentWire {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, site.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for key, values := range extra {
		req.Header[key] = slices.Clone(values)
	}
	res, err := site.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return contentWire{res.StatusCode, res.Header, string(raw)}
}

func assertContentWire(t *testing.T, got contentWire, status int, body string, headers http.Header) {
	t.Helper()
	if got.status != status || got.body != body {
		t.Fatalf("wire got %d %q; want %d %q", got.status, got.body, status, body)
	}
	for name, want := range headers {
		if actual := got.header.Values(name); !slices.Equal(actual, want) {
			t.Fatalf("%s got %q; want %q", name, actual, want)
		}
	}
}

func insertContentRow(t *testing.T, ctx context.Context, db *mongo.Database, collection string, row bson.M) {
	t.Helper()
	if _, err := db.Collection(collection).InsertOne(ctx, row); err != nil {
		t.Fatalf("seed %s: %v", collection, err)
	}
}

func countContentRows(t *testing.T, ctx context.Context, db *mongo.Database, collection string, filter bson.M, want int64) {
	t.Helper()
	actual, err := db.Collection(collection).CountDocuments(ctx, filter)
	if err != nil || actual != want {
		t.Fatalf("%s rows got %d (%v); want %d", collection, actual, err, want)
	}
}

func TestContentTagReplyWireOrder(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	site := fixtures.Start(t, "dev", db)
	insertContentRow(t, ctx, db, "user-auths", bson.M{"uid": int64(7), "UUID": "reviewer", "token": "active", "roles": bson.A{"tagger"}})
	insertContentRow(t, ctx, db, "rbac-roles", bson.M{"roleName": "tagger", "apiPathPermissions": bson.A{"/video/tag/create"}})
	const names = `[{"lang":"ja","extra":"echo","tagName":[{"name":"空","isDefault":false}]}]`
	const input = `{"tagNameList":` + names + `}`
	for _, tc := range []struct {
		name, body, cookie, wire, cache string
		rows                            int64
	}{
		{"map session rejection", input, "uid=7; token=expired", `{"message":"创建视频 TAG 时出错，用户未登录或未通过验证","success":false}`, "", 0},
		{"struct malformed shape", "{}", "uid=7; token=expired", `{"success":false,"message":"创建视频 TAG 时出错，请求参数不正确"}`, "no-store", 0},
		{"raw tag echo", input, "uid=7; token=active", `{"success":true,"message":"创建视频 TAG 成功","result":{"tagId":1,"tagNameList":` + names + `}}`, "no-store", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := http.Header{"Content-Type": {contentJSONType}, "Set-Cookie": nil}
			if tc.cache != "" {
				headers.Set("Cache-Control", tc.cache)
			} else {
				headers["Cache-Control"] = nil
			}
			got := requestContent(t, site, "POST", "/video/tag/create", tc.body, tc.cookie, "", nil)
			assertContentWire(t, got, 200, tc.wire+"\n", headers)
			countContentRows(t, ctx, db, "video-tags", bson.M{}, tc.rows)
		})
	}
}

func TestContentFeedMissingProfileWire(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	site := fixtures.Start(t, "dev", db)
	insertContentRow(t, ctx, db, "user-auths", bson.M{"UUID": "reader", "uid": int64(7), "token": "active"})
	headers := http.Header{"Content-Type": {contentJSONType}, "Cache-Control": {"no-store"}, "Set-Cookie": nil}
	const path = "/feed/getFeedContent?page=1&pageSize=3"
	get := func(want string) {
		t.Helper()
		got := requestContent(t, site, "GET", path, "", "uuid=reader; token=active", "", nil)
		assertContentWire(t, got, 200, want+"\n", headers)
	}
	get(`{"success":true,"message":"你没有关注任何用户","isLonely":{"noFollowing":true},"result":{"count":0,"content":[]}}`)
	insertContentRow(t, ctx, db, "followings", bson.M{"followerUuid": "reader", "followingUuid": "orphan"})
	insertContentRow(t, ctx, db, "videos", bson.M{"videoId": int64(8), "pendingReview": false, "uploaderUUID": "orphan", "title": "missing profile"})
	get(`{"success":true,"message":"获取动态内容成功","isLonely":false,"result":{"count":1,"content":[]}}`)
	// Fix the storage ID so the expected byte sequence does not depend on random data.
	id, err := bson.ObjectIDFromHex("123456789012345678901234")
	if err != nil {
		t.Fatal(err)
	}
	insertContentRow(t, ctx, db, "videos", bson.M{"_id": id, "videoId": int64(9), "pendingReview": false, "uploaderUUID": "second", "title": "present"})
	insertContentRow(t, ctx, db, "user-infos", bson.M{"UUID": "second", "uid": int64(9), "username": "Second"})
	insertContentRow(t, ctx, db, "followings", bson.M{"followerUuid": "reader", "followingUuid": "second"})
	get(`{"success":true,"message":"获取动态内容成功","isLonely":false,"result":{"count":2,"content":[{"_id":"123456789012345678901234","title":"present","uploader":"Second","videoId":9}]}}`)
}

func TestContentVideoVisitWireAndPersistence(t *testing.T) {
	testContentVisit(t, "direct")
}

func TestSharedVideoVisitsKeepEveryWireAndDurableEffect(t *testing.T) {
	for _, mode := range []string{"shadow", "flight", "l1"} {
		t.Run(mode, func(t *testing.T) { testContentVisit(t, mode) })
	}
}

func testContentVisit(t *testing.T, mode string) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	cfg := map[string]string{
		"ADMISSION_ALLOWED_ORIGINS": contentOrigin, "ADMISSION_ENFORCE_ORIGIN": "guarded",
		"CORS_ALLOWED_ORIGINS": contentOrigin,
	}
	if mode != "direct" {
		cfg["VIDEO_DETAIL_MODE"] = mode
		cfg["VIDEO_DETAIL_WRITER_EPOCH"] = "test-data-source"
	}
	site := fixtures.StartWithConfig(t, "dev", db, cfg)
	insertContentRow(t, ctx, db, "user-auths", bson.M{"uid": int64(7), "UUID": "reader", "token": "active"})
	insertContentRow(t, ctx, db, "user-infos", bson.M{"uid": int64(8), "UUID": "owner", "username": "Owner", "_publicDetailRevision": int64(1)})
	id, err := bson.ObjectIDFromHex("123456789012345678901234")
	if err != nil {
		t.Fatal(err)
	}
	insertContentRow(t, ctx, db, "videos", bson.M{"_publicDetailRevision": int64(1), "_id": id, "videoId": int64(41), "title": "Light", "pendingReview": false, "uploaderUUID": "owner", "watchedCount": int64(9)})
	insertContentRow(t, ctx, db, "videos", bson.M{"videoId": int64(42), "pendingReview": true, "uploaderUUID": "owner"})
	const member = "uuid=reader; token=active"
	const prefix = `{"success":true,"message":"视频页 - 获取视频成功","video":{"_id":"123456789012345678901234","title":"Light","uploaderInfo":{"isFollowing":false,"isSelf":false,"uid":8,"username":"Owner"},"uploaderUUID":"owner",`
	const suffix = `},"isBlocked":false,"isBlockedByOther":false,"isHidden":false}`
	const anonymous = prefix + `"videoId":41,"watchedCount":9` + suffix
	const verified = prefix + `"userHasDownvoted":false,"userHasUpvoted":false,"videoDownvoteCount":0,"videoId":41,"videoUpvoteCount":0,"watchedCount":9` + suffix
	const missing = `{"success":false,"message":"视频页 - 未获取到视频","isBlocked":false,"isBlockedByOther":false,"isHidden":false}`
	const blocked = `{"success":true,"message":"视频页 - 未获取到视频，你已屏蔽该用户","isBlocked":true,"isBlockedByOther":false,"isHidden":false}`
	visit := func(video, cookie, origin, want string) {
		t.Helper()
		got := requestContent(t, site, "GET", "/video?videoId="+video, "", cookie, origin, nil)
		headers := http.Header{"Content-Type": {contentJSONType}, "Cache-Control": {"no-store"}, "Set-Cookie": nil}
		if origin == contentOrigin {
			headers.Set("Access-Control-Allow-Origin", origin)
			headers.Set("Access-Control-Allow-Credentials", "true")
		} else {
			headers["Access-Control-Allow-Origin"] = nil
		}
		assertContentWire(t, got, 200, want+"\n", headers)
	}
	noVisits := func() {
		t.Helper()
		countContentRows(t, ctx, db, "video-watch-records", bson.M{}, 0)
		countContentRows(t, ctx, db, "browsing-histories", bson.M{}, 0)
	}
	visit("41", "", "", anonymous)
	noVisits()
	visit("41", "uuid=reader; token=expired", "", anonymous)
	noVisits()
	visit("41", member, "https://foreign.example", verified)
	noVisits()
	visit("42", member, contentOrigin, missing)
	noVisits()
	insertContentRow(t, ctx, db, "blocklists", bson.M{"operatorUUID": "reader", "operatorUid": int64(7), "value": "owner", "type": "block"})
	visit("41", member, contentOrigin, blocked)
	noVisits()
	if _, err := db.Collection("blocklists").DeleteOne(ctx, bson.M{"operatorUUID": "reader"}); err != nil {
		t.Fatal(err)
	}
	visit("41", member, contentOrigin, verified)
	watchKey := bson.M{"UUID": "reader", "uid": int64(7), "videoId": int64(41)}
	historyKey := bson.M{"UUID": "reader", "uid": int64(7), "category": "video", "id": "41"}
	countContentRows(t, ctx, db, "video-watch-records", watchKey, 1)
	countContentRows(t, ctx, db, "browsing-histories", historyKey, 1)
	var history struct {
		Updated int64   `bson:"lastUpdateDateTime"`
		Edited  int64   `bson:"editDateTime"`
		Anchor  *string `bson:"anchor"`
	}
	collection := db.Collection("browsing-histories")
	if err := collection.FindOne(ctx, historyKey).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if history.Anchor != nil || history.Updated <= 0 || history.Updated != history.Edited {
		t.Fatal("initial history fields differ", history)
	}
	countContentRows(t, ctx, db, "video-watch-records", bson.M{"UUID": "reader", "videoId": int64(41), "watchDateTime": history.Updated, "createBy": "reader", "editBy": "reader"}, 1)
	watchDays := int64(1)
	for range 2 {
		previous := time.UnixMilli(history.Updated).Local()
		if _, err := collection.UpdateOne(ctx, historyKey, bson.M{"$set": bson.M{"anchor": "00:45", "lastUpdateDateTime": 1}}); err != nil {
			t.Fatal(err)
		}
		visit("41", member, "", verified)
		countContentRows(t, ctx, db, "browsing-histories", historyKey, 1)
		if err := collection.FindOne(ctx, historyKey).Decode(&history); err != nil {
			t.Fatal(err)
		}
		if history.Anchor == nil || *history.Anchor != "00:45" || history.Updated <= 1 || history.Edited != history.Updated {
			t.Fatal("repeat visit failed to refresh history or preserved the wrong anchor", history)
		}
		current := time.UnixMilli(history.Updated).Local()
		if previous.Year() != current.Year() || previous.YearDay() != current.YearDay() {
			watchDays++
		}
		countContentRows(t, ctx, db, "video-watch-records", watchKey, watchDays)
	}
	countContentRows(t, ctx, db, "videos", bson.M{"videoId": int64(41), "watchedCount": int64(9)}, 1)
}
