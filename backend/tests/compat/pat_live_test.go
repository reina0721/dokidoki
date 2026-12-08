package compat_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
)

func TestPATLiveAuthorizationAndRestrictions(t *testing.T) {
	srv := fixtures.StartZeroConfig(t, "dev", nil)
	ds := srv.DataStore(t)
	ctx := t.Context()
	now := time.Now().UnixMilli()
	if err := ds.Collection("rbac-roles").InsertOne(ctx, datastore.Document{
		"roleUuid": "0194a1b0-7c42-7000-8d00-000000000001", "roleName": "moderator",
		"apiPathPermissions": []string{"admin.accounts.moderate"},
		"creatorUuid":        "system", "lastEditorUuid": "system", "createDateTime": now, "editDateTime": now,
	}); err != nil {
		t.Fatal(err)
	}
	moderator := seedUserWithSession(t, ctx, ds, 400, []string{"moderator"})
	member := seedUserWithSession(t, ctx, ds, 401, nil)
	const tokens = "/api/v1/me/tokens"
	const me = "/api/v1/me"
	const restriction = "/api/v1/admin/users/401/restriction"
	const forbidden = "auth.scope_forbidden"
	call := func(method, path, bearer string, payload any, want int, code string) map[string]any {
		t.Helper()
		status, _, body := doJSON(t, srv, method, path, bearer, payload, nil)
		failure, _ := body["error"].(map[string]any)
		if status != want || (code != "" && failure["code"] != code) {
			t.Fatalf("%s %s returned %d %v, want %d %q", method, path, status, failure, want, code)
		}
		return body
	}
	issue := func(u seededUser, scope string) (string, string) {
		t.Helper()
		result := call(http.MethodPost, tokens, u.token, map[string]any{"name": "test", "scopes": []string{scope}}, http.StatusCreated, "")
		data, _ := result["data"].(map[string]any)
		item, _ := data["item"].(map[string]any)
		id, _ := item["id"].(string)
		token, _ := data["token"].(string)
		if !strings.HasPrefix(token, "dk_pat_") || id == "" {
			t.Fatal("issued token or identifier missing")
		}
		return token, id
	}
	pat, id := issue(member, "profile:read")
	adminPAT, adminID := issue(moderator, "profile:read")
	call(http.MethodGet, me, pat, nil, http.StatusOK, "")
	call(http.MethodGet, "/api/v1/users/400", pat, nil, http.StatusOK, "")
	call(http.MethodGet, "/api/v1/feed", pat, nil, http.StatusForbidden, forbidden)
	call(http.MethodGet, "/api/v1/videos", pat, nil, http.StatusForbidden, forbidden)
	call(http.MethodPatch, "/api/v1/me/settings", pat, map[string]any{"locale": "en"}, http.StatusForbidden, forbidden)
	call(http.MethodGet, tokens, pat, nil, http.StatusForbidden, forbidden)
	call(http.MethodPost, tokens, pat, map[string]any{"name": "nested", "scopes": []string{"profile:read"}}, http.StatusForbidden, forbidden)
	call(http.MethodGet, "/api/v1/pats/scopes", pat, nil, http.StatusForbidden, forbidden)
	call(http.MethodDelete, tokens+"/"+id, pat, nil, http.StatusForbidden, forbidden)
	call(http.MethodGet, me, adminPAT, nil, http.StatusOK, "")
	mute := map[string]any{"state": "muted", "durationSeconds": 3600}
	call(http.MethodPut, restriction, adminPAT, mute, http.StatusForbidden, forbidden)
	call(http.MethodGet, me, pat, nil, http.StatusOK, "")
	call(http.MethodPut, restriction, moderator.token, mute, http.StatusOK, "")
	call(http.MethodGet, me, pat, nil, http.StatusForbidden, "auth.account_muted_until")
	call(http.MethodDelete, restriction, moderator.token, nil, http.StatusOK, "")
	call(http.MethodGet, me, pat, nil, http.StatusOK, "")
	call(http.MethodPut, restriction, moderator.token, map[string]any{"state": "banned"}, http.StatusOK, "")
	call(http.MethodGet, me, pat, nil, http.StatusForbidden, "auth.account_banned")
	call(http.MethodGet, "/api/v1/users/400", pat, nil, http.StatusForbidden, "auth.account_banned")
	call(http.MethodDelete, tokens+"/"+adminID, moderator.token, nil, http.StatusNoContent, "")
	call(http.MethodGet, me, adminPAT, nil, http.StatusUnauthorized, "auth.unauthenticated")
}
