package acceptance_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestFollowOriginFollowsBothPathChecksAndUnfollowLocks(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	const follow = "/feed/following"
	const remove = "/feed/unfollowing"
	const trusted = "https://trusted.example.test"
	const other = "https://other.example.test"
	site, stop := fixtures.Open(t, "dev", db, map[string]string{"ADMISSION_ENFORCE_ORIGIN": "guarded", "ADMISSION_ALLOWED_ORIGINS": trusted})
	defer stop()
	if _, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "allowed", "apiPathPermissions": bson.A{follow}}); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"actor", "target", "unpermitted"} {
		roles := bson.A{"allowed"}
		if id == "unpermitted" {
			roles = bson.A{}
		}
		_, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": id, "uid": int64(i + 1), "email": id + "@example.test", "emailLowerCase": id + "@example.test", "token": "session-" + id, "roles": roles, "_blockWriteLock": "preimage"})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []struct {
		path, body, origin, token string
		status                    int
		message                   string
		live, archived            int64
	}{
		{follow, `{"followingUid":3}`, other, "session-actor", 403, "", 0, 0},
		{follow, `{"followingUid":2}`, other, "stale", 200, "关注用户失败，非法用户", 0, 0},
		{follow, `{"followingUid":2}`, other, "session-actor", 200, "关注用户失败，非法用户", 0, 0},
		{follow, `{"followingUid":2}`, trusted, "session-actor", 200, "关注用户成功！", 1, 0},
		{remove, `{"unfollowingUid":2}`, trusted, "stale", 200, "取消关注用户失败，非法用户", 1, 0},
		{remove, `{"unfollowingUid":2}`, other, "session-actor", 200, "取消关注用户失败，非法用户", 1, 0},
		{remove, `{"unfollowingUid":2}`, trusted, "session-actor", 200, "取消关注用户成功！", 0, 1},
	} {
		req, err := http.NewRequestWithContext(ctx, "POST", site.URL+s.path, strings.NewReader(s.body))
		if err != nil {
			t.Fatal(err)
		}
		fixtures.SetSession(req, "actor", s.token)
		req.Header.Set("Origin", s.origin)
		req.Header.Set("Content-Type", "application/json")
		res, err := site.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != s.status {
			t.Fatalf("unexpected %s response status %d", s.path, res.StatusCode)
		}
		if s.message != "" {
			var out struct{ Message string }
			if json.Unmarshal(data, &out) != nil || out.Message != s.message {
				t.Fatalf("%s changed its decision: %s", s.path, out.Message)
			}
		}
		for name, want := range map[string]int64{"followings": s.live, "unfollowings": s.archived} {
			n, err := db.Collection(name).CountDocuments(ctx, bson.M{"followerUuid": "actor", "followingUuid": "target"})
			if err != nil || n != want {
				t.Fatalf("%s count %d", name, n)
			}
		}
		if err := db.Collection("user-auths").FindOne(ctx, bson.M{"UUID": "actor", "_blockWriteLock": "preimage"}).Err(); err != nil {
			t.Fatal("session preimage not restored")
		}
	}
}
