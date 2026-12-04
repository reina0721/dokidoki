package acceptance

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"io"
	"net/http"
	"strings"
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

func TestFeedContentAndAuthorProjection(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	insert := func(name string, doc bson.M) {
		t.Helper()
		if _, err := db.Collection(name).InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
	for i, name := range []string{"one", "two", "three"} {
		roles := bson.A{"user"}
		if name == "three" {
			roles = bson.A{"guest"}
		}
		insert("user-auths", bson.M{"uid": float64(i + 1), "UUID": name, "token": "session-" + name, "email": name + "@invalid.test", "emailLowerCase": name + "@invalid.test", "roles": roles})
		insert("user-infos", bson.M{"uid": float64(i + 1), "UUID": name, "username": name, "userNickname": "N" + name, "signature": "hidden"})
	}
	server := fixtures.Start(t, "dev", db)
	call := func(method, path, body, cookies string, expected int, success bool) map[string]any {
		t.Helper()
		status, raw := request(t, server, method, path, body, cookies)
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil || status != expected || out["success"] != success {
			t.Fatalf("%s status=%d body=%s err=%v", path, status, raw, err)
		}
		return out
	}
	const me = "uuid=one; token=session-one"
	const them = "uuid=two; token=session-two"
	const content = "/feed/getFeedContent"
	if d := call("GET", content, "", "", 200, false); d["isLonely"] != false || d["result"] != nil {
		t.Fatal(d)
	}
	if d := call("GET", content, "", me, 200, true); d["isLonely"].(map[string]any)["noFollowing"] != true {
		t.Fatal(d)
	}
	insert("followings", bson.M{"followerUuid": "one", "followingUuid": "two"})
	insert("feed-groups", bson.M{"feedGroupUuid": "empty", "feedGroupCreatorUuid": "one", "uuidList": bson.A{}})
	insert("feed-groups", bson.M{"feedGroupUuid": "group", "feedGroupCreatorUuid": "one", "uuidList": bson.A{"two", "missing-profile"}})
	insert("feed-groups", bson.M{"feedGroupUuid": "group-only", "feedGroupCreatorUuid": "one", "uuidList": bson.A{"three"}})
	if d := call("GET", content+"?feedGroupUuid=empty", "", me, 200, true); d["isLonely"].(map[string]any)["noUserInFeedGroup"] != true {
		t.Fatal(d)
	}
	if d := call("GET", content+"?feedGroupUuid=group", "", them, 200, false); d["isLonely"].(map[string]any)["noUserInFeedGroup"] != true || d["result"] != nil {
		t.Fatal(d)
	}
	for i, author := range []string{"two", "two", "two", "missing-profile", "two"} {
		insert("videos", bson.M{"videoId": i + 1, "uploaderUUID": author, "pendingReview": i == 4, "pushToFeed": false, "uploadDate": i + 1, "title": "V"})
	}
	// Three is in a group but is never followed. The original feed bindings
	// must keep the two author sources distinct even when both find videos.
	insert("videos", bson.M{"videoId": 6, "uploaderUUID": "three", "pendingReview": false, "pushToFeed": false, "uploadDate": 6, "title": "Group-only video"})
	insert("blocklists", bson.M{"operatorUUID": "one", "value": "two", "type": "block"})
	for _, tc := range []struct {
		path  string
		count float64
		ids   []float64
		nick  string
	}{
		{content + "?page=1&pageSize=2", 3, []float64{2, 1}, "Ntwo"},
		{content + "?page=2&pageSize=2", 3, []float64{3}, "Ntwo"},
		{content + "?feedGroupUuid=group", 4, []float64{3, 2, 1}, "Ntwo"},
		{content + "?feedGroupUuid=group-only", 1, []float64{6}, "Nthree"},
	} {
		d := call("GET", tc.path, "", me, 200, true)
		v := d["result"].(map[string]any)
		rows := v["content"].([]any)
		if d["isLonely"] != false || v["count"] != tc.count || len(rows) != len(tc.ids) {
			t.Fatal(d)
		}
		for i, id := range tc.ids {
			row := rows[i].(map[string]any)
			if row["videoId"] != id || row["uploaderNickname"] != tc.nick || row["uploaderUUID"] != nil {
				t.Fatal(row)
			}
		}
	}
	call("GET", content+"?page=0", "", me, 200, false)
}
