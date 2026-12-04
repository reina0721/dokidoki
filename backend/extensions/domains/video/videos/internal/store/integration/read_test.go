package integration_test

import (
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestVideoReadHTTPMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	put := func(name string, row bson.M) {
		t.Helper()
		if _, err := db.Collection(name).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	put("user-auths", bson.M{"UUID": "a", "uid": float64(1), "email": "a@example.test", "emailLowerCase": "a@example.test", "token": "a-t", "userDataBootstrapHint": "a-h"})
	put("user-auths", bson.M{"UUID": "b", "uid": int64(2), "email": "b@example.test", "emailLowerCase": "b@example.test", "token": "b-t"})
	put("user-infos", bson.M{"UUID": "b", "uid": float64(2), "username": "author", "userNickname": "Author", "signature": "hello", "label": bson.A{bson.M{"id": 5}}, "gender": "custom"})
	put("videos", bson.M{"videoId": float64(9), "title": "first", "uploaderUUID": "b", "uploaderId": float64(2), "pendingReview": false, "uploadDate": 1, "watchedCount": int64(33), "videoPart": bson.A{bson.M{"id": 1, "videoPartTitle": "Part A", "link": "link"}}, "videoTagList": bson.A{bson.M{"tagId": 51}, bson.M{"tagId": 52}}, "ensureOriginal": true, "pushToFeed": false})
	put("videos", bson.M{"videoId": int64(10), "title": "later", "uploaderUUID": "b", "uploaderId": int64(2), "pendingReview": false, "uploadDate": 2, "videoTagList": bson.A{bson.M{"tagId": 51}}})
	put("videos", bson.M{"videoId": int64(11), "title": "pending", "uploaderUUID": "b", "uploaderId": int64(2), "pendingReview": true, "uploadDate": 3, "videoTagList": bson.A{bson.M{"tagId": 51}, bson.M{"tagId": 52}}})
	put("videos", bson.M{"videoId": int64(12), "title": "orphan", "uploaderUUID": "missing", "uploaderId": int64(3), "pendingReview": false, "uploadDate": 4, "videoTagList": bson.A{bson.M{"tagId": 51}}})
	put("followings", bson.M{"followerUuid": "a", "followingUuid": "b"})
	// Per-user vote checks use uid; old records can differ in the UUID field.
	put("video-upvotes", bson.M{"videoId": 9, "uid": 1, "UUID": "old", "invalidFlag": false})
	put("video-downvotes", bson.M{"videoId": 9, "uid": 7, "UUID": "a", "invalidFlag": false})
	put("video-downvotes", bson.M{"videoId": 9, "uid": 1, "UUID": "old", "invalidFlag": true})
	put("blocklists", bson.M{"type": "block", "operatorUUID": "b", "operatorUid": 2, "value": "a"})
	put("blocklists", bson.M{"type": "keyword", "operatorUUID": "a", "value": "LATER"})
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	metricsAddress := socket.Addr().String()
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	server := fixtures.StartWithConfig(t, "dev", db, map[string]string{"TELEMETRY_METRICS_LISTEN": metricsAddress})
	const auth = "uuid=a; token=a-t; uid=100"
	call := func(method, path, body, cookie string, success bool) map[string]any {
		return testsupport.CallSiteJSON(t, server.Client(), server.URL, method, path, body, cookie, success)
	}
	list := func(data map[string]any, n int) []any {
		t.Helper()
		rows := data["videos"].([]any)
		if data["videosCount"] != float64(n) || len(rows) != n {
			t.Fatal(data)
		}
		return rows
	}
	live := func(coll string, filter bson.M, n int64) {
		t.Helper()
		got, err := db.Collection(coll).CountDocuments(ctx, filter)
		if err != nil || got != n {
			t.Fatalf("%s: got %d, want %d: %v", coll, got, n, err)
		}
	}
	rows := list(call("GET", "/video/home", "", "", true), 2)
	first := rows[0].(map[string]any)
	if first["title"] != "later" || first["uploader"] != "author" || first["uploaderNickname"] != "Author" || first["isBlockedByOther"] != nil || first["videoPart"] != nil {
		t.Fatal(first)
	}
	rows = list(call("GET", "/video/home", "", "uid=1; uuid=different; user-data-bootstrap-hint=a-h", true), 1)
	if row := rows[0].(map[string]any); row["videoId"] != float64(9) || row["isBlockedByOther"] != true {
		t.Fatal(row)
	}
	if out := call("GET", "/video/exists?videoId=9ignored", "", "", true); out["exist"] != true {
		t.Fatal(out)
	}
	if out := call("GET", "/video/exists?videoId=11", "", "", false); out["exist"] != false {
		t.Fatal(out)
	}
	call("GET", "/video?videoId=12", "", "", false)
	detail := call("GET", "/video?videoId=9", "", "uuid=a; token=wrong", true)
	video := detail["video"].(map[string]any)
	if video["videoUpvoteCount"] != nil || video["watchedCount"] != float64(33) || video["uploaderInfo"].(map[string]any)["isFollowing"] != false || video["uploaderInfo"].(map[string]any)["gender"] != nil {
		t.Fatal(detail)
	}
	live("browsing-histories", bson.M{}, 0)
	live("video-watch-records", bson.M{}, 0)
	call("POST", "/history/merge", `{"uuid":"a","category":"video","id":"9","anchor":"00:45"}`, auth, true)
	legacy, err := db.Collection("browsing-histories").UpdateOne(ctx, bson.M{"UUID": "a", "uid": 1, "id": "9", "category": "video"}, bson.M{"$set": bson.M{"lastUpdateDateTime": 100}})
	if err != nil || legacy.MatchedCount != 1 {
		t.Fatalf("seed prior view: result=%v err=%v", legacy, err)
	}
	for i := 0; i < 2; i++ {
		detail = call("GET", "/video?videoId=9", "", auth, true)
		video = detail["video"].(map[string]any)
		if detail["isBlockedByOther"] != true || detail["isBlocked"] != false || video["watchedCount"] != float64(33) || video["videoUpvoteCount"] != float64(1) || video["videoDownvoteCount"] != float64(1) || video["userHasUpvoted"] != true || video["userHasDownvoted"] != false || video["uploaderInfo"].(map[string]any)["isFollowing"] != true {
			t.Fatal(detail)
		}
	}
	live("browsing-histories", bson.M{"UUID": "a", "uid": 1, "id": "9", "category": "video", "anchor": "00:45", "lastUpdateDateTime": bson.M{"$gt": 100}}, 1)
	live("video-watch-records", bson.M{"UUID": "a", "uid": 1, "videoId": 9, "watchDateTime": bson.M{"$gt": 0}, "createBy": "a", "editBy": "a"}, 1)
	live("videos", bson.M{"videoId": 9, "watchedCount": 33}, 1)
	list(call("GET", "/video/user?uid=2", "", auth, true), 2)
	list(call("GET", "/video/user?uid=999", "", "", true), 0)
	put("blocklists", bson.M{"type": "block", "operatorUUID": "a", "operatorUid": 1, "value": "b"})
	if out := call("GET", "/video?videoId=10", "", auth, true); out["video"] != nil || out["isBlocked"] != true || out["isBlockedByOther"] != true {
		t.Fatal(out)
	}
	live("video-watch-records", bson.M{"videoId": 10}, 0)
	out := call("GET", "/video/user?uid=2", "", auth, true)
	list(out, 0)
	if out["isBlocked"] != true {
		t.Fatal(out)
	}
	rows = list(call("POST", "/video/search/tag", `{"tagId":[51,52]}`, "", true), 1)
	tagRow := rows[0].(map[string]any)
	if tagRow["videoId"] != float64(9) || tagRow["uploaderInfo"].(map[string]any)["gender"] != "custom" || tagRow["id"] != tagRow["_id"] || tagRow["pushToFeed"] != nil {
		t.Fatal(tagRow)
	}
	list(call("POST", "/video/search/tag", `{"tagId":[52,99]}`, "", true), 0)
	list(call("POST", "/video/search/tag", `{"tagId":[]}`, "", false), 0)
	list(call("GET", "/video/search?keyword=first", "", "", false), 0)
	es := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/videos/_search" || r.Method != "POST" {
			http.NotFound(w, r)
			return
		}
		var input struct {
			Query struct {
				Term struct {
					Keyword string `json:"query"`
				} `json:"query_string"`
			} `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "bad request", 400)
			return
		}
		ids := []int64{11, 12, 10, 9, 10}
		switch input.Query.Term.Keyword {
		case "absent":
			ids = nil
		case "pending":
			ids = []int64{11, 12}
		case "unavailable":
			http.Error(w, "unavailable", 503)
			return
		}
		hits := []map[string]any{}
		for _, id := range ids {
			hits = append(hits, map[string]any{"_source": map[string]int64{"kvid": id}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": map[string]any{"hits": hits}})
	}))
	defer es.Close()
	searchServer := fixtures.StartWithConfig(t, "dev", db, map[string]string{"ELASTICSEARCH_CLUSTER_HOST": es.URL, "ELASTICSEARCH_ADMIN_USERNAME": "test", "ELASTICSEARCH_ADMIN_PASSWORD": "test", "ELASTICSEARCH_VIDEO_INDEX": "videos"})
	for _, tc := range []struct {
		term    string
		count   int
		success bool
	}{{"first", 2, true}, {"absent", 0, true}, {"pending", 0, true}, {"unavailable", 0, false}} {
		results := list(testsupport.CallSiteJSON(t, searchServer.Client(), searchServer.URL, "GET", "/video/search?keyword="+tc.term, "", "", tc.success), tc.count)
		if tc.count > 0 {
			first, second := results[0].(map[string]any), results[1].(map[string]any)
			if first["title"] != "later" || second["title"] != "first" || first["uploader"] != "author" || first["_id"] != nil {
				t.Fatal(results)
			}
		}
	}
	put("blocklists", bson.M{"operatorUUID": "a", "operatorUid": "malformed", "value": "b", "type": "block"})
	if failed := call("GET", "/video?videoId=9", "", auth, false); failed["video"] != nil {
		t.Fatal(failed)
	}
	list(call("GET", "/video/user?uid=2", "", auth, false), 0)
	put("blocklists", bson.M{"operatorUUID": "a", "type": "keyword", "value": bson.M{"unexpected": "value"}})
	list(call("GET", "/video/home", "", "uid=1; user-data-bootstrap-hint=a-h", false), 0)

	// Legacy CodeWithScope is supported by BSON, but its NaN cannot be JSON.
	// The v1 encoder commits no body in this case; never send a second envelope.
	put("videos", bson.M{"videoId": int64(19), "pendingReview": false, "uploaderUUID": "b", "description": bson.CodeWithScope{Code: "private-content", Scope: bson.D{{Key: "legacy", Value: math.NaN()}}}})
	status, body, err := testsupport.Request(ctx, server.Client(), server.URL, "GET", "/video?videoId=19", "", "")
	if err != nil || status != http.StatusOK || len(body) != 0 {
		t.Fatalf("legacy encoding failure: status=%d, bytes=%d, error=%v", status, len(body), err)
	}

	status, metrics, err := testsupport.Request(ctx, &http.Client{Timeout: 5 * time.Second}, "http://"+metricsAddress, "GET", "/metrics", "", "")
	if err != nil || status != http.StatusOK || !strings.Contains(string(metrics), `dokidoki_observations_total{operation="GET",outcome="encode_error",signal="http.server"} 1`+"\n") || strings.Contains(string(metrics), "private-content") {
		t.Fatal("stored value did not produce one bounded encode_error observation")
	}
}
