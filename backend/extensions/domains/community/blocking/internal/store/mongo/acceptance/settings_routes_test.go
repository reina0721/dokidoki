package acceptance_test

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/identityhttp"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestBlockSettingsRoutesMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	insert := func(c string, doc bson.M) {
		t.Helper()
		if _, err := db.Collection(c).InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
	for i, uuid := range []string{"alice", "bob"} {
		insert("user-auths", bson.M{"UUID": uuid, "uid": float64(i + 1), "email": uuid + "@example.test", "emailLowerCase": uuid + "@example.test", "token": "session-" + uuid})
		insert("user-infos", bson.M{"UUID": uuid, "uid": float64(i + 1), "username": uuid, "userNickname": "N", "avatar": "A", "signature": "private"})
	}
	insert("video-tags", bson.M{"tagId": int32(3), "tagName": bson.A{bson.M{"lang": "ja", "name": "ねこ"}}})
	client := identityhttp.Start(t, ctx, db)
	const alice = "uuid=alice; token=session-alice; uid=999"
	const bob = "uuid=bob; token=session-bob"
	call := func(t *testing.T, method, path, body, cookies string, success bool) map[string]any {
		t.Helper()
		w, err := client.Send(method, path, body, cookies)
		if err != nil {
			t.Fatal(err)
		}
		var data map[string]any
		if err := json.Unmarshal(w.Body, &data); err != nil || w.Code != 200 || data["success"] != success || data["message"] == "" {
			t.Fatalf("%s %s: %d %s (%v)", method, path, w.Code, string(w.Body), err)
		}
		return data
	}
	for _, cookies := range []string{"", "uuid=alice; token=wrong", "uid=1; token=session-alice"} {
		out := call(t, "GET", "/block/list?type=unrecognized", "", cookies, false)
		if out["blocklistCount"] != float64(-1) || out["result"] != nil {
			t.Fatal(out)
		}
	}
	out := call(t, "GET", "/block/list?type=unrecognized", "", alice, false)
	if _, present := out["blocklistCount"]; present {
		t.Fatal(out)
	}
	empty := call(t, "GET", "/block/list?type=tag", "", alice, true)
	if empty["blocklistCount"] != nil || len(empty["result"].([]any)) != 0 {
		t.Fatal(empty)
	}
	for _, tc := range []struct{ path, kind, body, value string }{
		{"user", "block", `{"blockUid":2}`, "bob"},
		{"hideuser", "hide", `{"hideUid":2}`, "bob"},
		{"tag", "tag", `{"tagId":3.0}`, "3"},
		{"keyword", "keyword", `{"blockKeyword":"test"}`, "test"},
		{"regex", "regex", `{"blockRegex":"^hi"}`, "^hi"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			add := call(t, "POST", "/block/"+tc.path, tc.body, alice, true)
			if _, ok := add["unsafeRegex"]; ok != (tc.kind == "regex") {
				t.Fatal(add)
			}
			call(t, "POST", "/block/"+tc.path, tc.body, alice, false)
			if tc.kind != "block" && tc.kind != "hide" {
				call(t, "POST", "/block/"+tc.path, tc.body, bob, true)
			}
			out := call(t, "GET", "/block/list?type="+tc.kind+"&page=0&pageSize=0", "", alice, true)
			entries := out["result"].([]any)
			if len(entries) != 1 || out["blocklistCount"] != float64(1) {
				t.Fatal(out)
			}
			row := entries[0].(map[string]any)
			if row["type"] != tc.kind || row["value"] != tc.value || row["createDateTime"] == nil || row["_id"] == nil || row["operatorUid"] != nil || row["operatorUUID"] != nil {
				t.Fatal(row)
			}
			if tc.kind == "block" || tc.kind == "hide" {
				if row["uid"] != float64(2) || row["username"] != "bob" || row["userNickname"] != "N" || row["avatar"] != "A" || row["signature"] != nil {
					t.Fatal(row)
				}
			}
			if tc.kind == "tag" {
				tag := row["tag"].(map[string]any)
				if tag["tagId"] != float64(3) || tag["tagName"].([]any)[0].(map[string]any)["name"] != "ねこ" {
					t.Fatal(tag)
				}
			}
			call(t, "DELETE", "/block/delete/"+tc.path, tc.body, "uuid=alice; token=invalid", false)
			gone := call(t, "DELETE", "/block/delete/"+tc.path, tc.body, alice, true)
			if _, ok := gone["unsafeRegex"]; ok {
				t.Fatal(gone)
			}
			call(t, "DELETE", "/block/delete/"+tc.path, tc.body, alice, false)
			if tc.kind != "block" && tc.kind != "hide" {
				other := call(t, "GET", "/block/list?type="+tc.kind, "", bob, true)
				if other["blocklistCount"] != float64(1) {
					t.Fatal(other)
				}
			}
		})
	}
	count, err := db.Collection("unblocklists").CountDocuments(ctx, bson.M{"operatorUUID": "alice", "operatorUid": 1, "_operatorUUID_": "alice", "_operatorUid_": 1})
	if err != nil || count != 5 {
		t.Fatalf("archive count %d: %v", count, err)
	}
	bad := call(t, "POST", "/block/regex", `{"blockRegex":"["}`, alice, false)
	if bad["unsafeRegex"] != false {
		t.Fatal(bad)
	}
	duplicate := call(t, "POST", "/block/user", `{"blockUid":1}`, alice, false)
	if duplicate["message"] != "屏蔽用户失败，不能屏蔽自己" {
		t.Fatal(duplicate)
	}
	// The settings page sends zero for both page inputs to fetch every keyword.
	docs := make([]any, 0, 101)
	for i := 0; i < 101; i++ {
		docs = append(docs, bson.M{"type": "keyword", "value": strconv.Itoa(i), "operatorUUID": "alice", "createDateTime": int64(i)})
	}
	if _, err := db.Collection("blocklists").InsertMany(ctx, docs); err != nil {
		t.Fatal(err)
	}
	page := func(query string, size int, first string) {
		t.Helper()
		out := call(t, "GET", "/block/list?type=keyword"+query, "", alice, true)
		rows := out["result"].([]any)
		if out["blocklistCount"] != float64(101) || len(rows) != size || rows[0].(map[string]any)["value"] != first {
			t.Fatalf("query %q count=%v len=%d", query, out["blocklistCount"], len(rows))
		}
	}
	page("", 100, "100")
	page("&page=0&pageSize=0", 101, "100")
	page("&page=2&pageSize=1", 1, "99")
	page("&pageSize=", 1, "100")
	page("&page=unknown&pageSize=1", 101, "100")
	insert("blocklists", bson.M{"type": "tag", "value": "42", "operatorUUID": "alice", "createDateTime": 1})
	orphan := call(t, "GET", "/block/list?type=tag", "", alice, true)["result"].([]any)[0].(map[string]any)
	if orphan["value"] != "42" || orphan["tag"] != nil {
		t.Fatal(orphan)
	}
	insert("blocklists", bson.M{"type": "tag", "value": "bad", "operatorUUID": "alice", "createDateTime": 2})
	bad = call(t, "GET", "/block/list?type=tag", "", alice, false)
	if bad["message"] != "获取黑名单失败，查询数据失败" || bad["blocklistCount"] != nil || bad["result"] != nil {
		t.Fatal(bad)
	}
	insert("blocklists", bson.M{"type": "block", "value": "removed-profile", "operatorUUID": "alice", "createDateTime": 3})
	out = call(t, "GET", "/block/list?type=block&page=1&pageSize=1", "", alice, true)
	entries := out["result"].([]any)
	if out["blocklistCount"] != 1.0 || len(entries) != 1 {
		t.Fatal(out)
	}
	removed := entries[0].(map[string]any)
	if removed["value"] != "removed-profile" || removed["uid"] != nil || removed["username"] != nil || removed["avatar"] != nil {
		t.Fatal(removed)
	}
}
