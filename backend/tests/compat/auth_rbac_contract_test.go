package compat_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"golang.org/x/crypto/argon2"
)

func TestServerfullAuthAndRBACSlotsRetireLegacyShims(t *testing.T) {
	c := serverfull.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	// Modern sessionguard slots MUST be hosted by platform.sessionguard with cardinality 1.
	for _, slot := range []string{"sessionguard.session-resolver@1", "sessionguard.permission-check@1"} {
		if graph.Hosts[slot] != "platform.sessionguard" {
			t.Errorf("slot %s host = %q, want platform.sessionguard", slot, graph.Hosts[slot])
		}
	}
	// Retired legacy shims MUST NOT exist anywhere in serverfull.
	for _, retired := range []string{"sessionguard.sessions@1", "sessionguard.paths@1", "validation.rules@1"} {
		if owner, ok := graph.Hosts[retired]; ok {
			t.Errorf("retired legacy slot %s still hosted by %s", retired, owner)
		}
	}
	for _, retiredUnit := range []string{"domains.accounts.subject", "platform.validation.dto"} {
		if slices.Contains(c.Profile.Selected, retiredUnit) {
			t.Errorf("retired legacy unit %s still selected in serverfull", retiredUnit)
		}
	}
	if prov := graph.Providers["domains.secrets.http"]["secrets.read@1"]; prov != "integrations.secretreader.read" {
		t.Fatalf("domains.secrets.http must consume secrets.read@1 from integrations.secretreader.read, got %q", prov)
	}
}

func TestServerfullSecretsRejectsCookieOnlyWithCORSIntactLive(t *testing.T) {
	site := fixtures.StartZeroConfig(t, "dev", nil)

	req := httptest.NewRequest(http.MethodGet, site.URL+"/api/v1/admin/secrets/staging", nil)
	req.RequestURI = ""
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("Accept-Language", "zh-CN")
	fixtures.SetSession(req, "cookie-token-not-allowed")

	resp, err := site.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for cookie-only secrets call, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatalf("CORS header stripped on 401: %+v", resp.Header)
	}
	if resp.Header.Get("Content-Language") != "zh-Hans" {
		t.Fatalf("expected zh-Hans error message, got %q", resp.Header.Get("Content-Language"))
	}
	var env transport.ErrorEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil || env.Error.Code != "auth.bearer_required" {
		t.Fatalf("expected auth.bearer_required, got %+v (%v)", env, err)
	}
}

func TestConsoleMePermissionsAndElevateToAuditLogsLive(t *testing.T) {
	srv := fixtures.StartZeroConfig(t, "dev", nil)
	ds := srv.DataStore(t)
	ctx := t.Context()
	now := time.Now().UnixMilli()

	// Seed a scoped auditor role WITHOUT admin.rbac.users.read (so /admin/users/{uid}/roles returns 403)
	if err := ds.Collection("rbac-roles").InsertOne(ctx, datastore.Document{
		"roleUuid":           "0194a1b0-7c42-7000-8e00-000000000001",
		"roleName":           "auditor",
		"apiPathPermissions": []string{"admin.audit.read", "admin.videos.moderate"},
		"creatorUuid":        "system",
		"lastEditorUuid":     "system",
		"createDateTime":     now,
		"editDateTime":       now,
	}); err != nil {
		t.Fatal(err)
	}

	user := seedUserWithSession(t, ctx, ds, 501, []string{"auditor"})
	salt := []byte("0123456789abcdef")
	sum := argon2.IDKey([]byte("console-pass-123"), salt, 1, 1024, 1, 32)
	hash := fmt.Sprintf("$argon2id$v=19$m=1024,t=1,p=1$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(sum),
	)
	if _, err := ds.Collection("user-auths").UpdateOne(ctx, datastore.Eq("UUID", user.accountID), datastore.NewMutation().Set("passwordHashHash", hash), false); err != nil {
		t.Fatal(err)
	}

	// 1. Scoped operator fetches own effective permissions via GET /api/v1/me/permissions using Cookie
	req := httptest.NewRequest(http.MethodGet, srv.URL+"/api/v1/me/permissions", nil)
	req.RequestURI = ""
	fixtures.SetSession(req, user.token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("GET /api/v1/me/permissions status=%d cc=%q", resp.StatusCode, resp.Header.Get("Cache-Control"))
	}
	var permsEnv struct {
		Data struct {
			AccountID   string   `json:"accountId"`
			UID         int64    `json:"uid"`
			Roles       []string `json:"roles"`
			Permissions []string `json:"permissions"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&permsEnv); err != nil {
		t.Fatal(err)
	}
	if permsEnv.Data.UID != 501 || !slices.Equal(permsEnv.Data.Permissions, []string{"admin.audit.read", "admin.videos.moderate"}) {
		t.Fatalf("unexpected /me/permissions payload: %+v", permsEnv.Data)
	}

	// 2. Cookie-only call to RequireBearerOnly /api/v1/admin/audit-logs is rejected with 401 auth.bearer_required
	auditCookieReq := httptest.NewRequest(http.MethodGet, srv.URL+"/api/v1/admin/audit-logs", nil)
	auditCookieReq.RequestURI = ""
	fixtures.SetSession(auditCookieReq, user.token)
	auditCookieResp, err := srv.Client().Do(auditCookieReq)
	if err != nil {
		t.Fatal(err)
	}
	auditCookieResp.Body.Close()
	if auditCookieResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for cookie-only audit-logs, got %d", auditCookieResp.StatusCode)
	}

	// 3. Step-up elevation via POST /api/v1/auth/elevate mints short-lived Bearer token without Set-Cookie
	elevBody, _ := json.Marshal(map[string]any{"password": "console-pass-123"})
	elevReq := httptest.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/elevate", bytes.NewReader(elevBody))
	elevReq.RequestURI = ""
	elevReq.Header.Set("Content-Type", "application/json")
	elevReq.Header.Set("Origin", "http://localhost:3100")
	fixtures.SetSession(elevReq, user.token)
	elevResp, err := srv.Client().Do(elevReq)
	if err != nil {
		t.Fatal(err)
	}
	defer elevResp.Body.Close()
	if elevResp.StatusCode != http.StatusCreated || elevResp.Header.Get("Set-Cookie") != "" {
		t.Fatalf("POST /api/v1/auth/elevate status=%d set-cookie=%q", elevResp.StatusCode, elevResp.Header.Get("Set-Cookie"))
	}
	var elevEnv struct {
		Data struct {
			SessionID   string `json:"sessionId"`
			BearerToken string `json:"bearerToken"`
			TTLSeconds  int64  `json:"ttlSeconds"`
		} `json:"data"`
	}
	if err := json.NewDecoder(elevResp.Body).Decode(&elevEnv); err != nil {
		t.Fatal(err)
	}
	if elevEnv.Data.BearerToken == "" || elevEnv.Data.TTLSeconds != 900 {
		t.Fatalf("unexpected elevate response: %+v", elevEnv.Data)
	}

	// 4. Elevated Bearer token succeeds on RequireBearerOnly /api/v1/admin/audit-logs
	auditBearerReq := httptest.NewRequest(http.MethodGet, srv.URL+"/api/v1/admin/audit-logs?page=1&pageSize=10", nil)
	auditBearerReq.RequestURI = ""
	auditBearerReq.Header.Set("Authorization", "Bearer "+elevEnv.Data.BearerToken)
	auditBearerResp, err := srv.Client().Do(auditBearerReq)
	if err != nil {
		t.Fatal(err)
	}
	defer auditBearerResp.Body.Close()
	if auditBearerResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on audit-logs with elevated bearer, got %d", auditBearerResp.StatusCode)
	}
}
