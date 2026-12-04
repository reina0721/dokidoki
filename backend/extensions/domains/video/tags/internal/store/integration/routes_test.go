package integration_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestVideoTagRoutesMongo(t *testing.T) {
	ctx, db := testsupport.VideoDatabase(t)
	server := fixtures.Start(t, "dev", db)
	_, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "tagger", "apiPathPermissions": bson.A{"/video/tag/create"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("user-auths").InsertOne(ctx, bson.M{"uid": 11, "UUID": "tagger", "token": "valid", "roles": bson.A{"tagger"}})
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body, cookie string, success bool) map[string]any {
		t.Helper()
		return testsupport.CallSiteJSON(t, server.Client(), server.URL, method, path, body, cookie, success)
	}
	const body = `{"tagId":999,"tagNameList":[{"lang":"en","tagName":[{"name":"Alpha","isDefault":true,"isOriginalTagName":false}]}]}`
	const path = "/video/tag/create"
	const cookie = "uid=11; token=valid; uuid=ignored"
	out := call("POST", path, "{}", "uid=11; token=stale", false)
	if out["message"] != "创建视频 TAG 时出错，请求参数不正确" {
		t.Fatal(out)
	}
	out = call("POST", path, body, "uid=11; token=stale", false)
	if out["message"] != "创建视频 TAG 时出错，用户未登录或未通过验证" {
		t.Fatal(out)
	}
	out = call("POST", path, body, cookie, true)
	tag := out["result"].(map[string]any)
	if tag["tagId"] != float64(1) || tag["_id"] != nil {
		t.Fatal(tag)
	}
	get := call("POST", "/video/tag/get", `{"tagId":[1,987]}`, "", true)
	found := get["result"].([]any)[0].(map[string]any)
	lang := found["tagNameList"].([]any)[0].(map[string]any)
	name := lang["tagName"].([]any)[0].(map[string]any)
	if found["_id"] == nil || lang["_id"] == nil || name["_id"] == nil || name["isOriginalTagName"] != false || found["editDateTime"] != nil {
		t.Fatal(found)
	}
	search := call("GET", "/video/tag/search?tagName=%5Ealp", "", "", true)
	if len(search["result"].([]any)) != 1 {
		t.Fatal(search)
	}
	empty := call("GET", "/video/tag/search?tagName=missing", "", "", true)
	if len(empty["result"].([]any)) != 0 {
		t.Fatal(empty)
	}
	for _, req := range []struct{ method, path, body string }{{"GET", "/video/tag/search", ""}, {"GET", "/video/tag/search?tagName=%5B", ""}, {"POST", "/video/tag/get", `{"tagId":[]}`}} {
		out := call(req.method, req.path, req.body, "", false)
		if _, ok := out["result"]; ok {
			t.Fatal(out)
		}
	}
	call("POST", path, body, cookie, false)
	var seq struct {
		Value int64 `bson:"sequenceValue"`
	}
	if err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "video-tag"}).Decode(&seq); err != nil || seq.Value != 1 {
		t.Fatalf("duplicate insert advanced sequence to %d (%v)", seq.Value, err)
	}
	_, err = db.Collection("video-tags").InsertOne(ctx, bson.M{"tagId": 50, "tagNameList": bson.A{bson.M{"lang": "ja", "tagName": bson.A{bson.M{"name": "先", "isDefault": true}}}}})
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	ids := make(chan int64, 2)
	errs := make(chan error, 2)
	for _, name := range []string{"parallelA", "parallelB"} {
		group.Add(1)
		go func() {
			defer group.Done()
			payload := strings.Replace(body, "Alpha", name, 1)
			status, raw, err := testsupport.Request(ctx, server.Client(), server.URL, "POST", path, payload, cookie)
			var result struct {
				Success bool
				Result  struct{ TagID int64 }
			}
			if err == nil {
				err = json.Unmarshal(raw, &result)
			}
			if err == nil && (status != 200 || !result.Success) {
				err = fmt.Errorf("concurrent create returned %d %s", status, raw)
			}
			id := result.Result.TagID
			ids <- id
			errs <- err
		}()
	}
	group.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	seen := map[int64]bool{}
	for id := range ids {
		seen[id] = true
	}
	if !seen[51] || !seen[52] {
		t.Fatal(seen)
	}
	const suppliedID = "abcdef0123456789abcdef01"
	const legacyNames = `{"tagNameList":[{"_id":null,"lang":"en","extra":"echo","tagName":[{"_id":{"$oid":"abcdef0123456789abcdef01"},"name":"legacy","isDefault":false},{"_id":{"$oid":"000000000000000000000000"},"name":"zero","isDefault":false}]}]}`
	created := call("POST", path, legacyNames, cookie, true)["result"].(map[string]any)
	echo := created["tagNameList"].([]any)[0].(map[string]any)
	if echo["extra"] != "echo" || echo["_id"] != nil || created["tagId"] != float64(53) {
		t.Fatal("creation must echo the submitted JSON", created)
	}
	loaded := call("POST", "/video/tag/get", `{"tagId":[53]}`, "", true)["result"].([]any)[0].(map[string]any)
	storedLanguage := loaded["tagNameList"].([]any)[0].(map[string]any)
	storedNames := storedLanguage["tagName"].([]any)
	storedName := storedNames[0].(map[string]any)
	// The baseline Mongo encoder omits the explicitly supplied NilObjectID.
	_, wroteZeroID := storedNames[1].(map[string]any)["_id"]
	if storedLanguage["_id"] == nil || storedLanguage["_id"] == suppliedID || storedName["_id"] != suppliedID || storedName["isDefault"] != false || wroteZeroID {
		t.Fatal("legacy nested ID or explicit false did not round trip", storedLanguage)
	}
}
