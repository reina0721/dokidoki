package integration_test

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestVideoManagementMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 60*time.Second)
	insert := func(name string, doc bson.M) {
		t.Helper()
		if _, err := db.Collection(name).InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
	insert("user-auths", bson.M{"UUID": "uploader", "uid": float64(6), "token": "session", "roles": bson.A{"reviewer"}})
	insert("user-infos", bson.M{"UUID": "uploader", "uid": float64(6), "username": "user", "userNickname": "昵称"})
	insert("rbac-roles", bson.M{"roleName": "reviewer", "apiPathPermissions": bson.A{"/video/upload", "/video/pending", "/video/delete", "/video/pending/approved"}})
	insert("removed-videos", bson.M{"videoId": 8})

	var mu sync.Mutex
	var indexed map[string]any
	var failOnce string
	es := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/media-sign" {
			fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://fixture.test/send"}}`)
			return
		}
		if r.URL.Query().Get("refresh") != "true" {
			t.Error("missing refresh")
		}
		if r.Method == "PUT" && r.URL.Path == "/videos/_doc/10" {
			if e := json.NewDecoder(r.Body).Decode(&indexed); e != nil {
				t.Error(e)
			}
			if failOnce == "put" {
				failOnce = ""
				http.Error(w, "temporary", 503)
				return
			}
			fmt.Fprint(w, `{"result":"updated"}`)
			return
		}
		if r.Method == "POST" && r.URL.Path == "/videos/_delete_by_query" {
			indexed = nil
			if failOnce == "delete" {
				failOnce = ""
				http.Error(w, "temporary", 503)
				return
			}
			fmt.Fprint(w, `{"deleted":1}`)
			return
		}
		t.Errorf("unexpected search request %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	}))
	defer es.Close()
	server := fixtures.StartWithConfig(t, "dev", db, map[string]string{"CF_IMAGES_ENDPOINT_URL": es.URL + "/media-sign", "CF_IMAGES_TOKEN": "test", "ELASTICSEARCH_CLUSTER_HOST": es.URL, "ELASTICSEARCH_ADMIN_USERNAME": "user", "ELASTICSEARCH_ADMIN_PASSWORD": "pass", "ELASTICSEARCH_VIDEO_INDEX": "videos"})
	const cookies = "uid=6; token=session; uuid=forged"
	call := func(method, path, body, cookie string, success bool) map[string]any {
		t.Helper()
		return testsupport.CallSiteJSON(t, server.Client(), server.URL, method, path, body, cookie, success)
	}
	request := `{"title":"Song","videoPart":[{"id":0,"videoPartTitle":"Part","link":"test-link"}],"image":"cover","uploaderId":6,"duration":3.5,"videoCategory":"music","copyright":"original","originalAuthor":"Author","originalLink":"source","pushToFeed":false,"ensureOriginal":true,"videoTagList":[{"tagId":7,"tagNameList":[{"lang":"ja","tagName":[{"name":"歌","isDefault":true}]}]}]}`
	cover := call("GET", "/video/cover/preUpload", "", cookies, true)["result"].(map[string]any)["fileName"].(string)
	request = strings.Replace(request, `"image":"cover"`, `"image":`+strconv.Quote(cover), 1)
	bad := call("POST", "/video/upload", "{}", "uid=6; token=stale", false)
	if bad["message"] != "上传时携带的参数不正确或搜索引擎客户端未连接" {
		t.Fatal(bad)
	}
	call("POST", "/video/upload", request, "uid=6; token=stale", false)
	call("POST", "/video/upload", strings.Replace(request, `"uploaderId":6`, `"uploaderId":5`, 1), cookies, false)
	call("POST", "/video/upload", strings.Replace(request, `"isDefault":true`, `"other":true`, 1), cookies, false)
	checkStage := func(stage string, count int64) {
		t.Helper()
		n, e := db.Collection("media-asset-references").CountDocuments(ctx, bson.M{"_id.entity": "video/10", "entityStage": stage})
		if e != nil || n != count {
			t.Fatal("video references stage", stage, n, e)
		}
	}
	got := call("POST", "/video/upload", request, cookies, true)
	if e := db.Collection("media-asset-references").FindOne(ctx, bson.M{"purpose": "video-cover", "owner": "6", "source": "pending"}).Err(); e != nil {
		t.Fatal("submitted controlled cover missing", e)
	}
	if got["videoId"] != float64(10) {
		t.Fatal("reserved/recovered sequence", got)
	}
	pending := call("GET", "/video/pending", "", "uid=6; token=stale", false)
	if pending["videosCount"] != float64(0) || len(pending["videos"].([]any)) != 0 {
		t.Fatal(pending)
	}
	pending = call("GET", "/video/pending", "", cookies, true)
	video := pending["videos"].([]any)[0].(map[string]any)
	if pending["videosCount"] != float64(1) || video["uploader"] != "昵称" || video["id"] != video["_id"] || video["videoPart"].([]any)[0].(map[string]any)["id"] != float64(0) {
		t.Fatal(video)
	}
	var stored struct {
		ID   bson.ObjectID `bson:"_id"`
		Tags []struct {
			ID     bson.ObjectID `bson:"_id"`
			Edited int64         `bson:"editDateTime"`
		} `bson:"videoTagList"`
	}
	if e := db.Collection("videos").FindOne(ctx, bson.M{"uploaderUUID": "uploader", "pendingReview": true}).Decode(&stored); e != nil || len(stored.Tags) != 1 || stored.Tags[0].ID.IsZero() || stored.Tags[0].Edited <= 0 {
		t.Fatal(e, stored)
	}
	const byID = `{"videoId":10}`
	call("DELETE", "/video/delete", byID, cookies, false)
	setFailure := func(mode string) { mu.Lock(); failOnce = mode; mu.Unlock() }
	checkIndex := func(published bool) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if (indexed != nil) != published {
			t.Fatal("incorrect index state", indexed)
		}
		if published && (indexed["kvid"] != float64(10) || indexed["title"] != "Song" || indexed["uploaderUUID"] != nil) {
			t.Fatal(indexed)
		}
	}
	setFailure("put")
	call("POST", "/video/pending/approved", byID, cookies, false)
	checkIndex(false)
	call("GET", "/video/pending", "", cookies, true)
	call("POST", "/video/pending/approved", byID, cookies, true)
	call("POST", "/video/pending/approved", byID, cookies, true)
	checkIndex(true)
	checkStage("approved", 2)
	call("GET", "/video/pending", "", cookies, false)
	setFailure("delete")
	call("DELETE", "/video/delete", byID, cookies, false)
	checkIndex(true)
	if err := db.Collection("videos").FindOne(ctx, bson.M{"videoId": 10, "pendingReview": false, "_reviewIndexLock": bson.M{"$exists": false}}).Err(); err != nil {
		t.Fatal(err)
	}
	if n, err := db.Collection("removed-videos").CountDocuments(ctx, bson.M{"videoId": 10}); err != nil || n != 0 {
		t.Fatal("archive on failed delete", n, err)
	}
	// Concurrent reapproval/deletion must leave the same final state in
	// MongoDB and the index, regardless of which write acquired the lock first.
	type wireResult struct {
		VideoID int64 `json:"videoId"`
		Success bool
		Message string
	}
	type result struct {
		wireResult
		err error
	}
	send := func(method, path, body string) result {
		status, raw, err := testsupport.Request(ctx, server.Client(), server.URL, method, path, body, cookies)
		out := result{err: err}
		if err != nil {
			return out
		}
		if status != http.StatusOK {
			out.err = fmt.Errorf("unexpected HTTP status %d", status)
			return out
		}
		out.err = json.Unmarshal(raw, &out.wireResult)
		return out
	}
	reviewed := make(chan result, 1)
	go func() { reviewed <- send("POST", "/video/pending/approved", byID) }()
	call("DELETE", "/video/delete", byID, cookies, true)
	raceResult := <-reviewed
	if raceResult.err != nil || !raceResult.Success && raceResult.Message != "通过待审核视频失败，视频不存在" {
		t.Fatal(raceResult)
	}
	checkIndex(false)
	checkStage("archived", 2)
	if err := db.Collection("removed-videos").FindOne(ctx, bson.M{"_id": stored.ID, "_operatorUid_": 6, "_operatorUUID_": "uploader", "originalLink": "source", "originalAuthor": "Author"}).Err(); err != nil {
		t.Fatal(err)
	}
	call("DELETE", "/video/delete", byID, cookies, false)
	call("POST", "/video/pending/approved", byID, cookies, false)

	// An insertion failure rolls back the sequence allocation. Concurrent
	// uploads can then claim the next IDs independently.
	insert("videos", bson.M{"videoId": 11})
	call("POST", "/video/upload", request, cookies, false)
	if err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "video", "sequenceValue": 10}).Err(); err != nil {
		t.Fatal("failed upload advanced sequence", err)
	}
	if _, err := db.Collection("videos").DeleteOne(ctx, bson.M{"videoId": 11}); err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(request), &decoded); err != nil {
		t.Fatal(err)
	}
	uploads := make(chan result, 4)
	for range 4 {
		go func() { uploads <- send("POST", "/video/upload", request) }()
	}
	ids := map[int64]bool{}
	for range 4 {
		reply := <-uploads
		if reply.err != nil || !reply.Success || ids[reply.VideoID] || reply.VideoID < 11 || reply.VideoID > 14 {
			t.Fatal(reply)
		}
		ids[reply.VideoID] = true
	}
	// The migrated DTO accepts a numeric zero and allows both boolean flags to be false.
	explicitFalse := strings.Replace(request, `"ensureOriginal":true`, `"ensureOriginal":false`, 1)
	want := call("POST", "/video/upload", explicitFalse, cookies, true)
	if err := db.Collection("videos").FindOne(ctx, bson.M{"videoId": want["videoId"], "videoPart.0.id": 0, "ensureOriginal": false, "pushToFeed": false}).Err(); err != nil {
		t.Fatal(err)
	}
	for _, badBody := range []string{
		strings.Replace(explicitFalse, `"id":0,`, "", 1),
		strings.Replace(explicitFalse, `"id":0`, `"_id":"malformed","id":0`, 1),
		strings.Replace(explicitFalse, `"tagId":7`, `"_id":"malformed","tagId":7`, 1),
	} {
		res := call("POST", "/video/upload", badBody, cookies, false)
		if res["message"] != "上传时携带的参数不正确或搜索引擎客户端未连接" || res["videoId"] != nil {
			t.Fatal(res)
		}
	}
	for _, tc := range []struct {
		name, member       string
		omitted, generated bool
	}{
		{"zero", `"_id":"000000000000000000000000",`, true, false},
		{"empty", `"_id":"",`, true, false},
		{"existing", `"_id":"00112233445566778899aabb",`, false, false},
		{"missing", "", false, true},
		{"null", `"_id":null,`, false, true},
	} {
		t.Run("embedded IDs/"+tc.name, func(t *testing.T) {
			body := request
			for _, key := range []string{`"id":0`, `"tagId":7`, `"lang":"ja"`, `"name":"歌"`} {
				body = strings.Replace(body, key, tc.member+key, 1)
			}
			result := call("POST", "/video/upload", body, cookies, true)
			row, err := db.Collection("videos").FindOne(ctx, bson.M{"videoId": result["videoId"]}).Raw()
			if err != nil {
				t.Fatal(err)
			}
			part := row.Lookup("videoPart").Array().Index(0).Document()
			tag := row.Lookup("videoTagList").Array().Index(0).Document()
			lang := tag.Lookup("tagNameList").Array().Index(0).Document()
			name := lang.Lookup("tagName").Array().Index(0).Document()
			var previous bson.ObjectID
			for _, embedded := range []bson.Raw{part, tag, lang, name} {
				field, err := embedded.LookupErr("_id")
				if tc.omitted {
					if err == nil {
						t.Fatalf("unexpected embedded _id %s", field)
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				id := field.ObjectID()
				if tc.generated {
					// One process generates these IDs using a wrapping 24-bit ObjectID counter.
					delta := (binary.BigEndian.Uint32(id[8:]) - binary.BigEndian.Uint32(previous[8:])) & 0xffffff
					if id.IsZero() || (!previous.IsZero() && (delta == 0 || delta >= 1<<23)) {
						t.Fatal("expected part, tag, language and name ID allocation order", id, previous)
					}
				} else if id.Hex() != "00112233445566778899aabb" {
					t.Fatal("replaced an existing embedded id", id)
				}
				previous = id
			}
		})
	}
}
