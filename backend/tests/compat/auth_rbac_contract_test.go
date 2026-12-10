package compat_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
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

func TestConsoleFirstRunSetupAndSuperAdminLive(t *testing.T) {
	srv := fixtures.StartZeroConfig(t, "dev", nil)

	// 1. Empty database reports initialized=false
	stResp, err := srv.Client().Get(srv.URL + "/api/v1/auth/setup/status")
	if err != nil {
		t.Fatal(err)
	}
	defer stResp.Body.Close()
	if stResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on setup/status, got %d", stResp.StatusCode)
	}
	var stEnv struct {
		Data struct {
			Initialized bool `json:"initialized"`
		} `json:"data"`
	}
	if err := json.NewDecoder(stResp.Body).Decode(&stEnv); err != nil {
		t.Fatal(err)
	}
	if stEnv.Data.Initialized {
		t.Fatal("expected initialized=false on empty database")
	}

	// 1b. Pre-setup topology read & probe succeed before first admin is created
	topoResp, err := srv.Client().Get(srv.URL + "/api/v1/setup/topology")
	if err != nil {
		t.Fatal(err)
	}
	defer topoResp.Body.Close()
	if topoResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on GET /api/v1/setup/topology before init, got %d", topoResp.StatusCode)
	}
	var topoEnv struct {
		Data struct {
			Topology struct {
				Stores []struct {
					ID       string `json:"id"`
					Driver   string `json:"driver"`
					Kind     string `json:"kind"`
					Locality string `json:"locality"`
				} `json:"stores"`
				Bindings struct {
					Default string `json:"default"`
					Jobs    string `json:"jobs"`
					Audit   string `json:"audit"`
					Cache   string `json:"cache"`
					Blob    string `json:"blob"`
					PubSub  string `json:"pubsub"`
				} `json:"bindings"`
			} `json:"topology"`
		} `json:"data"`
	}
	if err := json.NewDecoder(topoResp.Body).Decode(&topoEnv); err != nil {
		t.Fatal(err)
	}
	if len(topoEnv.Data.Topology.Stores) == 0 || topoEnv.Data.Topology.Bindings.Default == "" {
		t.Fatalf("expected default topology stores & bindings, got %+v", topoEnv.Data.Topology)
	}

	probeReq := httptest.NewRequest(http.MethodPost, srv.URL+"/api/v1/setup/probe", strings.NewReader(`{"driver":"memory","kind":"ephemeral","locality":"embedded_local"}`))
	probeReq.RequestURI = ""
	probeReq.Header.Set("Content-Type", "application/json")
	probeReq.Header.Set("Origin", "http://localhost:3100")
	probeResp, err := srv.Client().Do(probeReq)
	if err != nil {
		t.Fatal(err)
	}
	defer probeResp.Body.Close()
	if probeResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on POST /api/v1/setup/probe before init, got %d", probeResp.StatusCode)
	}

	// 2. POST /api/v1/auth/setup bootstraps uid=1 super_admin and issues session cookie
	setupBody := `{"email":"root@example.com","username":"rootadmin","password":"SetupPassword!234","nickname":"Site Owner"}`
	setupReq := httptest.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/setup", strings.NewReader(setupBody))
	setupReq.RequestURI = ""
	setupReq.Header.Set("Content-Type", "application/json")
	setupReq.Header.Set("Origin", "http://localhost:3100")
	setupResp, err := srv.Client().Do(setupReq)
	if err != nil {
		t.Fatal(err)
	}
	defer setupResp.Body.Close()
	if setupResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on first setup, got %d", setupResp.StatusCode)
	}
	var sessionCookie *http.Cookie
	for _, c := range setupResp.Cookies() {
		if c.Name == "dokidoki_session" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatal("expected dokidoki_session cookie from /api/v1/auth/setup")
	}

	// 3. Second POST /api/v1/auth/setup is permanently blocked with 409 Conflict
	dupReq := httptest.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/setup", strings.NewReader(setupBody))
	dupReq.RequestURI = ""
	dupReq.Header.Set("Content-Type", "application/json")
	dupReq.Header.Set("Origin", "http://localhost:3100")
	dupResp, err := srv.Client().Do(dupReq)
	if err != nil {
		t.Fatal(err)
	}
	defer dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate setup, got %d", dupResp.StatusCode)
	}

	// 3b. Pre-setup topology & probe endpoints are permanently locked (409) after init
	lockedTopoResp, err := srv.Client().Get(srv.URL + "/api/v1/setup/topology")
	if err != nil {
		t.Fatal(err)
	}
	defer lockedTopoResp.Body.Close()
	if lockedTopoResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on GET /api/v1/setup/topology after init, got %d", lockedTopoResp.StatusCode)
	}
	lockedProbeReq := httptest.NewRequest(http.MethodPost, srv.URL+"/api/v1/setup/probe", strings.NewReader(`{"driver":"memory","kind":"ephemeral","locality":"embedded_local"}`))
	lockedProbeReq.RequestURI = ""
	lockedProbeReq.Header.Set("Content-Type", "application/json")
	lockedProbeReq.Header.Set("Origin", "http://localhost:3100")
	lockedProbeResp, err := srv.Client().Do(lockedProbeReq)
	if err != nil {
		t.Fatal(err)
	}
	defer lockedProbeResp.Body.Close()
	if lockedProbeResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on POST /api/v1/setup/probe after init, got %d", lockedProbeResp.StatusCode)
	}
	lockedApplyReq := httptest.NewRequest(http.MethodPost, srv.URL+"/api/v1/setup/topology", strings.NewReader(`{"bindings":{}}`))
	lockedApplyReq.RequestURI = ""
	lockedApplyReq.Header.Set("Content-Type", "application/json")
	lockedApplyReq.Header.Set("Origin", "http://localhost:3100")
	lockedApplyResp, err := srv.Client().Do(lockedApplyReq)
	if err != nil {
		t.Fatal(err)
	}
	defer lockedApplyResp.Body.Close()
	if lockedApplyResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on POST /api/v1/setup/topology after init, got %d", lockedApplyResp.StatusCode)
	}

	// 4. setup/status now reports initialized=true
	st2Resp, err := srv.Client().Get(srv.URL + "/api/v1/auth/setup/status")
	if err != nil {
		t.Fatal(err)
	}
	defer st2Resp.Body.Close()
	if err := json.NewDecoder(st2Resp.Body).Decode(&stEnv); err != nil {
		t.Fatal(err)
	}
	if !stEnv.Data.Initialized {
		t.Fatal("expected initialized=true after setup")
	}

	// 5. Bootstrapped super_admin immediately passes /me/permissions, /api/v1/admin/users, and High-Sec elevate -> audit-logs
	permReq := httptest.NewRequest(http.MethodGet, srv.URL+"/api/v1/me/permissions", nil)
	permReq.RequestURI = ""
	permReq.AddCookie(sessionCookie)
	permResp, err := srv.Client().Do(permReq)
	if err != nil {
		t.Fatal(err)
	}
	defer permResp.Body.Close()
	if permResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /me/permissions, got %d", permResp.StatusCode)
	}
	var permEnv struct {
		Data struct {
			Roles       []string `json:"roles"`
			Permissions []string `json:"permissions"`
		} `json:"data"`
	}
	if err := json.NewDecoder(permResp.Body).Decode(&permEnv); err != nil {
		t.Fatal(err)
	}
	if len(permEnv.Data.Permissions) == 0 || permEnv.Data.Permissions[0] != "*" {
		t.Fatalf("expected wildcard '*' permission for super_admin, got %+v", permEnv.Data)
	}

	usersReq := httptest.NewRequest(http.MethodGet, srv.URL+"/api/v1/admin/users", nil)
	usersReq.RequestURI = ""
	usersReq.AddCookie(sessionCookie)
	usersResp, err := srv.Client().Do(usersReq)
	if err != nil {
		t.Fatal(err)
	}
	defer usersResp.Body.Close()
	if usersResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/admin/users for bootstrapped super_admin, got %d", usersResp.StatusCode)
	}

	elevReq := httptest.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/elevate", strings.NewReader(`{"password":"SetupPassword!234"}`))
	elevReq.RequestURI = ""
	elevReq.Header.Set("Content-Type", "application/json")
	elevReq.Header.Set("Origin", "http://localhost:3100")
	elevReq.AddCookie(sessionCookie)
	elevResp, err := srv.Client().Do(elevReq)
	if err != nil {
		t.Fatal(err)
	}
	defer elevResp.Body.Close()
	if elevResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on /api/v1/auth/elevate for super_admin, got %d", elevResp.StatusCode)
	}
	var elevEnv struct {
		Data struct {
			BearerToken string `json:"bearerToken"`
		} `json:"data"`
	}
	if err := json.NewDecoder(elevResp.Body).Decode(&elevEnv); err != nil {
		t.Fatal(err)
	}
	auditReq := httptest.NewRequest(http.MethodGet, srv.URL+"/api/v1/admin/audit-logs?page=1&pageSize=10", nil)
	auditReq.RequestURI = ""
	auditReq.Header.Set("Authorization", "Bearer "+elevEnv.Data.BearerToken)
	auditResp, err := srv.Client().Do(auditReq)
	if err != nil {
		t.Fatal(err)
	}
	defer auditResp.Body.Close()
	if auditResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/admin/audit-logs for elevated super_admin, got %d", auditResp.StatusCode)
	}
}
