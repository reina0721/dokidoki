package integration_test

import (
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestDanmakuHTTPMongo(t *testing.T) {
	ctx, db := testsupport.VideoDatabase(t)
	insert := func(name string, row bson.M) {
		t.Helper()
		if _, err := db.Collection(name).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	for i, u := range []string{"a", "b"} {
		insert("user-auths", bson.M{"UUID": u, "uid": float64(i + 1), "email": u + "@example.test", "emailLowerCase": u + "@example.test", "token": u + "-t", "roles": bson.A{u}, "userDataBootstrapHint": u + "-h"})
		insert("rbac-roles", bson.M{"roleUuid": "role-" + u, "roleName": u, "apiPathPermissions": bson.A{"/video/danmaku/emit"}})
	}
	insert("videos", bson.M{"videoId": 9, "uploaderUUID": "b", "pendingReview": true})
	insert("blocklists", bson.M{"type": "keyword", "value": "SPOILER", "operatorUUID": "a"})
	insert("blocklists", bson.M{"type": "block", "value": "a", "operatorUUID": "b", "operatorUid": 2})
	server := fixtures.Start(t, "dev", db)
	call := func(method, path, body, cookies string, ok bool) map[string]any {
		t.Helper()
		return testsupport.CallSiteJSON(t, server.Client(), server.URL, method, path, body, cookies, ok)
	}
	{
		status, headers, raw, err := testsupport.RequestWithHeaders(t.Context(), server.Client(), server.URL, "POST", "/video/danmaku/emit", `{"videoId":9,"time":0,"text":"valid","color":"abc","fontSize":"small","mode":"rtl","enableRainbow":false}`, "uuid=b; token=stale")
		want := "{\"message\":\"" + "弹幕发送失败，用户校验未通过" + "\",\"success\":false}\n"
		if err != nil || status != 200 || len(headers.Values("Cache-Control")) != 0 || headers.Get("Content-Type") != "application/json; charset=utf-8" || string(raw) != want {
			t.Fatalf("stale session: status %d, content-type %q, cache %v, body %q, err %v", status, headers.Get("Content-Type"), headers.Values("Cache-Control"), raw, err)
		}
	}
	const b = "uuid=b; uid=2; token=b-t"
	const dan = `{"videoId":9,"time":1.25,"text":"hello","color":"Aa09","fontSize":"small","mode":"rtl","enableRainbow":false}`
	call("POST", "/video/danmaku/emit", strings.Replace(dan, "Aa09", "#ABC", 1), b, false)
	danReply := call("POST", "/video/danmaku/emit", dan, b, true)["danmaku"].(map[string]any)
	if danReply["uid"] != nil || danReply["UUID"] != nil || danReply["editDateTime"] != nil || danReply["time"] != 1.25 || danReply["enableRainbow"] != false {
		t.Fatal(danReply)
	}
	insert("danmakus", bson.M{"videoId": 9, "time": 4.0, "text": "SPOILER", "UUID": "b", "uid": 2, "fontSize": "unknown", "editDateTime": 1})
	views := call("GET", "/video/danmaku?videoId=9", "", "", true)["danmaku"].([]any)
	if len(views) != 2 || views[0].(map[string]any)["fontSize"] != "medium" || views[0].(map[string]any)["uuid"] != "b" {
		t.Fatal(views)
	}
	views = call("GET", "/video/danmaku?videoId=9", "", "uid=1; user-data-bootstrap-hint=a-h", true)["danmaku"].([]any)
	if len(views) != 1 || views[0].(map[string]any)["isBlockedByOther"] != true || views[0].(map[string]any)["UUID"] != "b" {
		t.Fatal(views)
	}
	views = call("GET", "/video/danmaku?videoId=10", "", "", true)["danmaku"].([]any)
	if len(views) != 0 {
		t.Fatal(views)
	}
}
