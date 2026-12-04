package integration_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestVideoDiscussionHTTPMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	insert := func(c string, row bson.M) {
		t.Helper()
		if _, err := db.Collection(c).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	count := func(c string, match bson.M, n int64) {
		t.Helper()
		got, err := db.Collection(c).CountDocuments(ctx, match)
		if err != nil || got != n {
			t.Fatalf("%s %v got %d want %d (%v)", c, match, got, n, err)
		}
	}
	for i, uuid := range []string{"a", "b", "staff", "noprofile"} {
		insert("user-auths", bson.M{"UUID": uuid, "uid": float64(i + 1), "email": uuid + "@example.test", "emailLowerCase": uuid + "@example.test", "token": uuid + "-t", "roles": bson.A{uuid}, "userDataBootstrapHint": uuid + "-h"})
		if uuid != "noprofile" {
			insert("user-infos", bson.M{"uid": float64(i + 1), "UUID": uuid, "username": uuid, "userBannerImage": "banner", "gender": "gender", "signature": "signature"})
		}
	}
	for _, u := range []string{"a", "b", "noprofile"} {
		insert("rbac-roles", bson.M{"roleUuid": "role-" + u, "roleName": u, "apiPathPermissions": bson.A{"/video/comment/emit", "/video/danmaku/emit"}})
	}
	insert("rbac-roles", bson.M{"roleUuid": "role-staff", "roleName": "staff", "apiPathPermissions": bson.A{"/video/comment/adminDeleteComment"}})
	insert("videos", bson.M{"videoId": float64(9), "uploaderUUID": "b", "pendingReview": true})
	insert("sequence-values", bson.M{"_id": "KVID-9", "sequenceValue": float64(5)})
	server := fixtures.StartWithConfig(t, "dev", db, nil)
	for _, tc := range []struct{ method, path, message string }{
		{"POST", "/video/comment/emit", "视频评论发送失败，用户校验未通过"},
		{"DELETE", "/video/comment/adminDeleteComment", "管理员删除视频评论失败，用户校验未通过"}} {
		status, headers, raw, err := testsupport.RequestWithHeaders(t.Context(), server.Client(), server.URL, tc.method, tc.path, `{"videoId":9,"text":"valid","commentRoute":"9.1"}`, "uuid=a; uid=3; token=stale")
		want := "{\"message\":\"" + tc.message + "\",\"success\":false}\n"
		if err != nil || status != 200 || len(headers.Values("Cache-Control")) != 0 || headers.Get("Content-Type") != "application/json; charset=utf-8" || string(raw) != want {
			t.Fatalf("stale session: status %d, content-type %q, cache %v, body %q, err %v", status, headers.Get("Content-Type"), headers.Values("Cache-Control"), raw, err)
		}
	}
	const a = "uuid=a; uid=1; token=a-t"
	const b = "uuid=b; uid=2; token=b-t"
	const staff = "uuid=ignored; uid=3; token=staff-t"
	call := func(method, path, body, cookies string, ok bool) map[string]any {
		t.Helper()
		return testsupport.CallSiteJSON(t, server.Client(), server.URL, method, path, body, cookies, ok)
	}
	denied := func(method, path, body, cookie string, status int) {
		t.Helper()
		got, raw, err := testsupport.Request(t.Context(), server.Client(), server.URL, method, path, body, cookie)
		if err != nil || got != status {
			t.Fatalf("%s: %d %s (%v)", path, got, raw, err)
		}
	}
	denied("POST", "/video/comment/emit", "{}", "", 500)
	denied("DELETE", "/video/comment/adminDeleteComment", "{}", a, 403)
	payload := `{"videoId":9,"text":"hello"}`
	if out := call("POST", "/video/comment/emit", "{}", "uuid=a; token=bad", false); out["message"] != "视频评论发送失败，视频评论数据错误" {
		t.Fatal(out)
	}
	call("POST", "/video/comment/emit", payload, "uuid=a; token=bad", false)
	call("POST", "/video/comment/emit", `{"videoId":9,"text":"`+strings.Repeat("🌸", 10000)+`"}`, a, false)
	call("POST", "/video/comment/emit", payload, "uuid=noprofile; token=noprofile-t", false)
	count("video-comments", bson.M{}, 0)
	count("sequence-values", bson.M{"_id": "KVID-9", "sequenceValue": 5}, 1)
	sent := call("POST", "/video/comment/emit", payload, a, true)["videoComment"].(map[string]any)
	id := sent["_id"].(string)
	route := sent["commentRoute"].(string)
	if route != "9.6" || sent["UUID"] != "a" || sent["uid"] != float64(1) || sent["isUpvote"] != false || sent["userInfo"].(map[string]any)["userBannerImage"] != "banner" || sent["__v"] != nil {
		t.Fatal(sent)
	}
	second := call("POST", "/video/comment/emit", `{"videoId":9,"text":"spoiler"}`, b, true)["videoComment"].(map[string]any)
	if second["commentIndex"] != float64(7) {
		t.Fatal(second)
	}
	// Legacy votes can contain mixed-case IDs, duplicate active records and stale counters.
	for i := 0; i < 2; i++ {
		insert("video-comment-upvotes", bson.M{"videoId": float64(9), "commentId": strings.ToUpper(id), "uid": 1, "UUID": "a", "invalidFlag": false, "deleteFlag": false})
	}
	vbody := fmt.Sprintf(`{"videoId":9,"id":"%s"}`, strings.ToUpper(id))
	call("POST", "/video/comment/upvote", vbody, a, false)
	count("video-comment-upvotes", bson.M{"uid": 1, "invalidFlag": false, "commentId": id}, 1)
	count("video-comments", bson.M{"commentRoute": route, "upvoteCount": 1, "downvoteCount": 0}, 1)
	call("POST", "/video/comment/downvote", vbody, a, true)
	call("DELETE", "/video/comment/upvote/cancel", vbody, a, false)
	call("DELETE", "/video/comment/downvote/cancel", vbody, a, true)
	call("POST", "/video/comment/upvote", vbody, "uid=1; token=b-t", false)
	call("POST", "/video/comment/upvote", `{"videoId":9,"id":"invalid"}`, "", false)
	call("POST", "/video/comment/upvote", vbody, a, true)
	call("DELETE", "/video/comment/upvote/cancel", vbody, a, true)
	// Concurrent requests by one account serialize against the comment revision.
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, raw, err := testsupport.Request(t.Context(), server.Client(), server.URL, http.MethodPost, "/video/comment/upvote", vbody, a)
			if err != nil || status != http.StatusOK {
				t.Errorf("concurrent vote: %d %s (%v)", status, raw, err)
			}
		}()
	}
	wg.Wait()
	count("video-comments", bson.M{"commentRoute": route, "upvoteCount": 1, "downvoteCount": 0}, 1)
	count("video-comment-upvotes", bson.M{"commentId": id, "uid": 1, "deleteFlag": false, "invalidFlag": false}, 1)
	get := func(cookie, query string, ok bool) map[string]any {
		return call("GET", "/video/comment?videoId=9"+query, "", cookie, ok)
	}
	all := get(a, "", true)
	rows := all["videoCommentList"].([]any)
	if len(rows) != 2 || all["videoCommentCount"] != float64(2) {
		t.Fatal(all)
	}
	first := rows[0].(map[string]any)
	if first["isUpvote"] != true || first["subComments"] != nil || first["voteRevision"] != nil || first["userInfo"].(map[string]any)["userBannerImage"] != nil {
		t.Fatal(first)
	}
	foreign := get("uuid=a", "", true)["videoCommentList"].([]any)[0].(map[string]any)
	if foreign["isUpvote"] != false {
		t.Fatal("unverified viewer votes", foreign)
	}
	unauth := get("uuid=a; token=bad", "", false)
	if unauth["videoCommentCount"] != float64(0) || len(unauth["videoCommentList"].([]any)) != 0 {
		t.Fatal(unauth)
	}
	limited := get(a, "&page=2&pageSize=1", true)
	if got := limited["videoCommentList"].([]any); len(got) != 1 || got[0].(map[string]any)["text"] != "spoiler" || limited["videoCommentCount"] != float64(2) {
		t.Fatal(limited)
	}
	insert("blocklists", bson.M{"type": "keyword", "value": "SPOILER", "operatorUUID": "a"})
	insert("blocklists", bson.M{"type": "block", "value": "a", "operatorUUID": "b", "operatorUid": 2})
	black := get(a, "", true)
	if black["videoCommentCount"] != float64(1) || len(black["videoCommentList"].([]any)) != 1 {
		t.Fatal(black)
	}
	if rejected := call("POST", "/video/comment/emit", payload, a, false); rejected["message"] != "评论发送失败，用户被其他用户屏蔽" {
		t.Fatal(rejected)
	}
	remove := fmt.Sprintf(`{"videoId":9,"commentRoute":"%s"}`, route)
	if bad := call("DELETE", "/video/comment/deleteSelfComment", remove, b, false); bad["message"] != "删除视频评论失败，只能删除自己的评论" {
		t.Fatal(bad)
	}
	call("DELETE", "/video/comment/deleteSelfComment", remove, a, true)
	call("DELETE", "/video/comment/adminDeleteComment", `{"videoId":9,"commentRoute":"9.7"}`, staff, true)
	count("removed-video-comments", bson.M{"commentRoute": "9.7", "UUID": "b", "_operatorUUID_": "staff", "_operatorUid_": 3}, 1)
	count("removed-video-comments", bson.M{"commentRoute": route, "UUID": "a", "_operatorUid_": 1}, 1)
	empty := get(a, "", true)
	if empty["videoCommentCount"] != nil || len(empty["videoCommentList"].([]any)) != 0 {
		t.Fatal(empty)
	}
	const dan = `{"videoId":9,"time":1.25,"text":"hello","color":"Aa09","fontSize":"small","mode":"rtl","enableRainbow":false}`
	call("POST", "/video/danmaku/emit", dan, a, false)
	insert("videos", bson.M{"videoId": 18, "uploaderUUID": "b"})
	insert("removed-video-comments", bson.M{"videoId": 18, "commentIndex": float64(22), "commentRoute": "18.22"})
	const restored = `{"videoId":18,"text":"new"}`
	call("POST", "/video/comment/emit", restored, "uuid=noprofile; token=noprofile-t", false)
	count("sequence-values", bson.M{"_id": "KVID-18"}, 0)
	newFloor := call("POST", "/video/comment/emit", restored, b, true)["videoComment"].(map[string]any)
	if newFloor["commentRoute"] != "18.23" {
		t.Fatal(newFloor)
	}
}
