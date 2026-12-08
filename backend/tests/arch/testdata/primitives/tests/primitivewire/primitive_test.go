package primitivewire_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSelectedPrimitivesAcrossInstances(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 3*time.Minute)
	const actor, token = "time-fixture", "synthetic-session"
	if _, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": actor, "uid": int64(37), "userDataBootstrapHint": "synthetic-hint"}); err != nil {
		t.Fatal("seed failed")
	}
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": actor, "uid": int64(37), "username": actor}); err != nil {
		t.Fatal("seed failed")
	}
	expiry := time.Date(2034, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := db.Collection("user_sessions").InsertOne(ctx, bson.M{"sessionId": "0194a1b0-7c42-7000-8b20-000000000037", "accountId": actor, "uid": int64(37), "tokenHash": fmt.Sprintf("%x", sha256.Sum256([]byte(token))), "createdAt": time.Now().UnixMilli(), "lastSeenAt": time.Now().UnixMilli(), "expiresAt": expiry.UnixMilli(), "expiresAtDate": expiry}); err != nil {
		t.Fatal(err)
	}
	call := func(s *fixtures.Server, method, path, body string, status int) []*http.Cookie {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, method, s.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		fixtures.SetBearer(r, token)

		r.Header.Set("Content-Type", "application/json")
		resp, err := s.Client().Do(r)
		if err != nil {
			t.Fatal("fixture request failed")
		}
		defer resp.Body.Close()
		var wire struct {
			Data  struct{ TargetID string }
			Error struct{ Code string }
		}
		if resp.StatusCode != status || json.NewDecoder(resp.Body).Decode(&wire) != nil || (status == 200 && wire.Data.TargetID != "17") || (status == 503 && wire.Error.Code != "pats.unavailable") {
			t.Fatalf("%s status %d, response %+v", path, resp.StatusCode, wire)
		}
		return resp.Cookies()
	}
	a := time.Date(2032, 11, 7, 5, 30, 0, 0, time.UTC)
	b := a.Add(-time.Hour)
	start := func(at time.Time) *fixtures.Server {
		return fixtures.StartWithConfig(t, "dev", db, map[string]string{"OBJECT_STORAGE_SIGNING_SECRET": "fixture-local-signing-secret", "FIXTURE_WALL_TIME": at.Format(time.RFC3339)})
	}
	left, right := start(a), start(b)
	var id string
	for i, step := range []struct {
		server *fixtures.Server
		at     time.Time
	}{{left, a}, {right, b}, {left, a}} {
		call(step.server, http.MethodPut, "/api/v1/me/history/video/17", `{"title":"fixture"}`, 200)
		var row struct {
			ID      string `bson:"_id"`
			Updated int64  `bson:"updatedAt"`
			Created int64  `bson:"createdAt"`
		}
		if err := db.Collection("browsing-histories").FindOne(ctx, bson.M{"accountId": actor}).Decode(&row); err != nil || row.ID == "" || row.Updated != step.at.UnixMilli() || row.Created != a.UnixMilli() {
			t.Fatalf("wrong history timestamp: %+v, %v", row, err)
		}
		if i == 0 {
			id = row.ID
		} else if row.ID != id {
			t.Fatal("clock rollback replaced the durable key")
		}
	}
	var before, after bson.Raw
	auth := db.Collection("user-auths")
	if err := auth.FindOne(ctx, bson.M{"UUID": actor}).Decode(&before); err != nil {
		t.Fatal("could not read account")
	}
	if cookies := call(left, http.MethodPost, "/api/v1/me/tokens", `{"name":"fixture","scopes":["profile:read"]}`, 503); len(cookies) != 0 {
		t.Fatal("entropy failure invalidated browser session")
	}
	if err := auth.FindOne(ctx, bson.M{"UUID": actor}).Decode(&after); err != nil || string(before) != string(after) {
		t.Fatal("entropy failure changed stored session")
	}
	if n, err := db.Collection("personal-access-tokens").CountDocuments(ctx, bson.M{}); err != nil || n != 0 {
		t.Fatalf("tokens after entropy failure = %d: %v", n, err)
	}
	n, err := db.Collection("browsing-histories").CountDocuments(ctx, bson.M{"accountId": actor})
	if err != nil || n != 1 {
		t.Fatalf("history rows=%d", n)
	}
}
