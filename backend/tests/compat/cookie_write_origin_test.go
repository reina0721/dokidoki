package compat_test

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"net/http"
	"strings"
	"testing"
)

// Exercise use cases which authenticate directly and profile reads that refresh
// or clear cookies. Inspect committed state as well as the existing JSON reply.
func TestCookieOriginForDirectWritesAndSelfRefresh(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	const uuid, credential = "origin-profile-fixture", "origin-session-fixture"
	const approved, other = "https://console.example.test", "https://other.example.test"
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"ADMISSION_ENFORCE_ORIGIN": "guarded", "ADMISSION_ALLOWED_ORIGINS": approved})
	for coll, doc := range map[string]bson.M{
		"user-auths": {"UUID": uuid, "uid": int64(77), "token": credential, "userDataBootstrapHint": "fixture-hint"},
		"user-infos": {"UUID": uuid, "uid": int64(77), "username": "originProfile"},
	} {
		if _, err := db.Collection(coll).InsertOne(ctx, doc); err != nil {
			t.Fatalf("failed to seed %s", coll)
		}
	}
	call := func(path, body, origin, token string) (bool, []*http.Cookie) {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, site.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		fixtures.SetSession(r, uuid, token)
		r.AddCookie(&http.Cookie{Name: "uid", Value: "77"})
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		res, err := site.Client().Do(r)
		if err != nil {
			t.Fatal("HTTPS operation failed")
		}
		defer res.Body.Close()
		var reply struct{ Success *bool }
		if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&reply) != nil || reply.Success == nil {
			t.Fatalf("%s response changed (status %d)", path, res.StatusCode)
		}
		return *reply.Success, res.Cookies()
	}
	for _, operation := range []struct{ path, body, collection, origin string }{
		{"/favorites/create", `{"favoritesTitle":"origin fixture"}`, "favorites", approved},
		{"/history/merge", `{"uuid":"origin-profile-fixture","category":"video","id":"17"}`, "browsing-histories", ""},
		{"/user/settings/update", `{"currentLocale":"en-US"}`, "user-settings", approved},
	} {
		for _, step := range []struct {
			origin string
			want   bool
			rows   int64
		}{{other, false, 0}, {operation.origin, true, 1}} {
			ok, _ := call(operation.path, operation.body, step.origin, credential)
			n, err := db.Collection(operation.collection).CountDocuments(ctx, bson.M{})
			if ok != step.want || err != nil || n != step.rows {
				t.Fatalf("%s: got success=%t, persisted=%d", operation.path, ok, n)
			}
		}
	}
	for _, step := range []struct {
		origin, token string
		success       bool
		cookies       int
	}{{other, credential, true, 0}, {approved, credential, true, 2}, {other, "stale", false, 0}, {"", "stale", false, 6}} {
		ok, cookies := call("/user/self", "{}", step.origin, step.token)
		if ok != step.success || len(cookies) != step.cookies {
			t.Fatalf("self: got success=%t cookies=%d; want %t/%d", ok, len(cookies), step.success, step.cookies)
		}
	}
}
