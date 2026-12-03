package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func request(t *testing.T, server *fixtures.Server, method, path, body, cookies string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", cookies)
	res, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, data
}
func TestFeedGroupRoutesMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	const own = "uuid=alice; token=valid"
	const other = "uuid=bob; token=other"
	const stale = "uuid=alice; token=stale"
	const admin = "uuid=mod; token=admin"
	paths := []string{"/feed/createFeedGroup", "/feed/addNewUid2FeedGroup", "/feed/createOrEditFeedGroupInfo"}
	adminPaths := []string{"/feed/administratorApproveFeedGroupInfoChange", "/feed/administratorDeleteFeedGroup"}
	_, err := db.Collection("rbac-roles").InsertMany(ctx, []bson.M{{"roleUuid": "role-member", "roleName": "member", "apiPathPermissions": paths}, {"roleUuid": "role-mod", "roleName": "mod", "apiPathPermissions": adminPaths}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("user-auths").InsertMany(ctx, []bson.M{{"uid": 1, "email": "user1@invalid.test", "emailLowerCase": "user1@invalid.test", "UUID": "alice", "token": "valid", "roles": bson.A{"member"}}, {"uid": 2, "email": "user2@invalid.test", "emailLowerCase": "user2@invalid.test", "UUID": "bob", "token": "other", "roles": bson.A{"member"}}, {"uid": 3, "email": "user3@invalid.test", "emailLowerCase": "user3@invalid.test", "UUID": "mod", "token": "admin", "roles": bson.A{"mod"}}, {"uid": 4, "email": "user4@invalid.test", "emailLowerCase": "user4@invalid.test", "UUID": "eve", "token": "fixture-eve"}, {"uid": 5, "email": "user5@invalid.test", "emailLowerCase": "user5@invalid.test", "UUID": "max", "token": "fixture-max"}})
	if err != nil {
		t.Fatal(err)
	}
	signer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(4096); err != nil || r.Header.Get("Authorization") != "Bearer test" {
			t.Errorf("bad signing request: %v", err)
		}
		if !strings.HasPrefix(r.FormValue("id"), "feed-group-cover-alice-") {
			t.Error("wrong upload prefix")
		}
		expiry, err := time.Parse(time.RFC3339, r.FormValue("expiry"))
		if err != nil || time.Until(expiry) < 650*time.Second || time.Until(expiry) > 665*time.Second {
			t.Errorf("unexpected expiry %v", expiry)
		}
		fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example.test/signed"}}`)
	}))
	defer signer.Close()
	server := fixtures.StartWithConfig(t, "dev", db, map[string]string{"CF_IMAGES_ENDPOINT_URL": signer.URL, "CF_IMAGES_TOKEN": "test"})
	call := func(method, name string, body map[string]any, cookies string, ok bool) map[string]any {
		t.Helper()
		var payload []byte
		if body != nil {
			var err error
			payload, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		status, response := request(t, server, method, "/feed/"+name, string(payload), cookies)
		var result map[string]any
		if err := json.Unmarshal(response, &result); err != nil || status != 200 || result["success"] != ok {
			t.Fatalf("%s status=%d response=%s error=%v", name, status, response, err)
		}
		return result
	}
	group := func(id string) map[string]any { return map[string]any{"feedGroupUuid": id} }
	list := func(cookies string) []any {
		t.Helper()
		return call("GET", "getFeedGroupList", nil, cookies, true)["result"].([]any)
	}
	if len(list(own)) != 0 {
		t.Fatal("expected empty group list")
	}
	status, body := request(t, server, "POST", "/feed/administratorApproveFeedGroupInfoChange", "{}", own)
	if status != 403 {
		t.Fatal(status, string(body))
	}
	out := call("POST", "createFeedGroup", nil, stale, false)
	if out["tooManyUidInOnce"] != false || !strings.HasSuffix(out["message"].(string), "参数不合法。") {
		t.Fatal(out)
	}
	out = call("POST", "addNewUid2FeedGroup", group("id"), stale, false)
	if out["tooManyUidInOnce"] != false || out["isOverload"] != false || !strings.HasSuffix(out["message"].(string), "非法用户") {
		t.Fatal(out)
	}
	out = call("POST", "createFeedGroup", map[string]any{"feedGroupName": "New", "withUidList": []int{2, 2, 3}, "withCustomCoverUrl": "cover"}, own, true)
	if len(out) != 3 || out["tooManyUidInOnce"] != false {
		t.Fatal(out)
	}
	rows := list(own)
	if len(rows) != 1 || len(list(other)) != 0 {
		t.Fatal(rows)
	}
	doc := rows[0].(map[string]any)
	id := doc["feedGroupUuid"].(string)
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id) || doc["isUpdatedAfterReview"] != nil || doc["__v"] != nil || !reflect.DeepEqual(doc["uuidList"], []any{"bob", "mod"}) || doc["customCover"] != "cover" {
		t.Fatal(doc)
	}
	many := make([]int, 51)
	for i := range many {
		many[i] = 1
	}
	for _, op := range []string{"addNewUid2FeedGroup", "removeUidFromFeedGroup"} {
		if v := call("POST", op, map[string]any{"feedGroupUuid": id, "uidList": many}, own, false); v["tooManyUidInOnce"] != true {
			t.Fatal(v)
		}
		if v := call("POST", op, map[string]any{"feedGroupUuid": id, "uidList": []int{999}}, own, false); !strings.Contains(v["message"].(string), "UUID 列表不合法") {
			t.Fatal(v)
		}
		call("POST", op, group(id), other, false)
	}
	out = call("POST", "addNewUid2FeedGroup", map[string]any{"feedGroupUuid": id, "uidList": []int{3, 1, 3}}, own, true)
	if values := out["feedGroupResult"].(map[string]any)["uuidList"]; !reflect.DeepEqual(values, []any{"mod", "alice", "bob"}) {
		t.Fatal(values)
	}
	out = call("POST", "removeUidFromFeedGroup", map[string]any{"feedGroupUuid": id, "uidList": []int{2, 2}}, own, true)
	if values := out["feedGroupResult"].(map[string]any)["uuidList"]; !reflect.DeepEqual(values, []any{"mod", "alice"}) {
		t.Fatal(values)
	}

	var wg sync.WaitGroup
	errorsOut := make(chan error, 2)
	for _, uid := range []float64{4, 5} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, _ := json.Marshal(map[string]any{"feedGroupUuid": id, "uidList": []float64{uid}})
			req, err := http.NewRequestWithContext(ctx, "POST", server.URL+"/feed/addNewUid2FeedGroup", bytes.NewReader(raw))
			if err == nil {
				req.Header.Set("Cookie", own)
				var res *http.Response
				res, err = server.Client().Do(req)
				if err == nil {
					var reply struct{ Success bool }
					err = json.NewDecoder(res.Body).Decode(&reply)
					res.Body.Close()
					if err == nil && (res.StatusCode != 200 || !reply.Success) {
						err = fmt.Errorf("concurrent membership request failed: status %d", res.StatusCode)
					}
				}
			}
			errorsOut <- err
		}()
	}
	wg.Wait()
	close(errorsOut)
	for e := range errorsOut {
		if e != nil {
			t.Fatal(e)
		}
	}
	if size := len(list(own)[0].(map[string]any)["uuidList"].([]any)); size != 4 {
		t.Fatalf("concurrent additions left %d members", size)
	}
	out = call("POST", "createOrEditFeedGroupInfo", group(id), own, true)
	edit := out["feedGroupResult"].(map[string]any)
	if edit["feedGroupName"] != "" || edit["customCover"] != "" || edit["isUpdatedAfterReview"] != true {
		t.Fatal(edit)
	}
	call("POST", "createOrEditFeedGroupInfo", group(id), other, false)
	if len(list(other)) != 0 {
		t.Fatal("another owner shadowed an existing group")
	}
	call("POST", "createOrEditFeedGroupInfo", group("seed-on-edit"), other, true)
	out = call("POST", "administratorApproveFeedGroupInfoChange", group("unknown"), admin, false)
	if out["message"] != "管理员通过动态分组信息更新审核成功" {
		t.Fatal(out)
	}
	if n, err := db.Collection("feed-groups").CountDocuments(ctx, bson.M{"feedGroupUuid": "unknown"}); err != nil || n != 0 {
		t.Fatalf("missing approval inserted %d records (%v)", n, err)
	}
	call("POST", "administratorApproveFeedGroupInfoChange", group(id), admin, false)
	if err := db.Collection("feed-groups").FindOne(ctx, bson.M{"feedGroupUuid": id, "isUpdatedAfterReview": false}).Err(); err != nil {
		t.Fatal(err)
	}
	signed := call("GET", "getFeedGroupCoverUploadSignedUrl", nil, own, true)["result"].(map[string]any)
	if signed["signedUrl"] != "https://upload.example.test/signed" || !strings.HasPrefix(signed["fileName"].(string), "feed-group-cover-alice-") {
		t.Fatal(signed)
	}
	call("POST", "createOrEditFeedGroupInfo", map[string]any{"feedGroupUuid": id, "feedGroupName": "with-cover", "feedGroupCustomCoverUrl": signed["fileName"]}, own, true)
	assertCover := func(want int64) {
		t.Helper()
		n, e := db.Collection("media-asset-references").CountDocuments(ctx, bson.M{"_id.entity": "group/" + id, "owner": "alice", "purpose": "group-cover", "source": "pending"})
		if e != nil || n != want {
			t.Fatal("group cover reference", n, want, e)
		}
	}
	assertCover(1)
	emptySigner := fixtures.Start(t, "dev", db)
	status, body = request(t, emptySigner, "GET", "/feed/getFeedGroupCoverUploadSignedUrl", "", own)
	if status != 204 || len(body) != 0 {
		t.Fatal(status, string(body))
	}
	large := make([]string, 10000)
	for i := range large {
		large[i] = fmt.Sprint("member-", i)
	}
	if _, err := db.Collection("feed-groups").UpdateOne(ctx, bson.M{"feedGroupUuid": id}, bson.M{"$set": bson.M{"uuidList": large}}); err != nil {
		t.Fatal(err)
	}
	out = call("POST", "addNewUid2FeedGroup", map[string]any{"feedGroupUuid": id, "uidList": []int{4}}, own, false)
	if out["isOverload"] != true || out["tooManyUidInOnce"] != false {
		t.Fatal(out)
	}
	call("DELETE", "deleteFeedGroup", group(id), other, true)
	out = call("DELETE", "administratorDeleteFeedGroup", group(id), admin, false)
	if out["message"] != "管理员通过动态分组信息更新审核成功" || len(list(own)) != 0 {
		t.Fatal(out)
	}
	assertCover(0)
	call("DELETE", "deleteFeedGroup", group("seed-on-edit"), other, true)
	if len(list(other)) != 0 {
		t.Fatal("owner deletion failed")
	}
}
