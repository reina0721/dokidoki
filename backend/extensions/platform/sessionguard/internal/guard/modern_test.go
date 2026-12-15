package guard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/cookie"
)

func TestRequireBearerOnlyRejectsCookiesInteractiveSessionsAndPreservesCORS(t *testing.T) {
	interactiveResolver := access.SessionResolver(func(_ context.Context, tok string) (access.Principal, bool, error) {
		switch tok {
		case "interactive-admin", "elevated-admin":
			return access.Principal{AccountID: "0194f000-0000-7000-8000-000000000001", UID: 1, SessionID: "s1"}, true, nil
		case "interactive-user", "elevated-user":
			return access.Principal{AccountID: "0194f000-0000-7000-8000-000000000002", UID: 2, SessionID: "s2"}, true, nil
		}
		return access.Principal{}, false, nil
	})
	elevatedDirectResolver := access.DirectSessionResolver(func(_ context.Context, tok string) (access.Principal, bool, error) {
		switch tok {
		case "elevated-admin":
			return access.Principal{AccountID: "0194f000-0000-7000-8000-000000000001", UID: 1, SessionID: "s-elev-1"}, true, nil
		case "elevated-user":
			return access.Principal{AccountID: "0194f000-0000-7000-8000-000000000002", UID: 2, SessionID: "s-elev-2"}, true, nil
		}
		return access.Principal{}, false, nil
	})
	perms := access.PermissionCheck(func(_ context.Context, p access.Principal, perm string) (bool, error) {
		return p.UID == 1 && perm == "admin.secrets.read", nil
	})
	auth := NewModernAuthWithOptions(Options{
		Resolver:       interactiveResolver,
		DirectResolver: elevatedDirectResolver,
		PermCheck:      perms,
	})

	var called bool
	h := auth.RequireBearerOnly("admin.secrets.read", func(w http.ResponseWriter, _ *http.Request, p access.Principal) {
		called = true
		if p.AuthMethod != access.AuthBearer || p.UID != 1 || p.SessionID != "s-elev-1" {
			t.Errorf("unexpected principal %+v", p)
		}
		w.WriteHeader(http.StatusOK)
	})

	// 1. Cookie-only request must return 401 auth.bearer_required and preserve CORS headers!
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/secrets/staging", nil)
	req.AddCookie(&http.Cookie{Name: cookie.SessionCookieName, Value: "interactive-admin"})
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans", "en"}))
	w := httptest.NewRecorder()
	w.Header().Set("Access-Control-Allow-Origin", "https://console.example.com")
	h.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized || w.Header().Get("Access-Control-Allow-Origin") != "https://console.example.com" || w.Header().Get("Content-Language") != "zh-Hans" {
		t.Fatalf("cookie rejection: code=%d cors=%q lang=%q", w.Code, w.Header().Get("Access-Control-Allow-Origin"), w.Header().Get("Content-Language"))
	}
	var env transport.ErrorEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || env.Error.Code != "auth.bearer_required" {
		t.Fatalf("expected auth.bearer_required, got %+v (%v)", env, err)
	}

	// 2. Ordinary interactive 30-day session replayed in Authorization: Bearer must be rejected with 401!
	//    (Even though the exact same token passes normal RequirePermission!)
	reqPerm := httptest.NewRequest(http.MethodGet, "/api/v1/admin/normal", nil)
	reqPerm.Header.Set("Authorization", "Bearer interactive-admin")
	wPerm := httptest.NewRecorder()
	auth.RequirePermission("admin.secrets.read", func(w http.ResponseWriter, _ *http.Request, _ access.Principal) {
		w.WriteHeader(http.StatusOK)
	}).ServeHTTP(wPerm, reqPerm)
	if wPerm.Code != http.StatusOK {
		t.Fatalf("expected interactive Bearer to still pass normal RequirePermission, got %d", wPerm.Code)
	}

	reqReplay := httptest.NewRequest(http.MethodGet, "/api/v1/admin/secrets/staging", nil)
	reqReplay.Header.Set("Authorization", "Bearer interactive-admin")
	wReplay := httptest.NewRecorder()
	wReplay.Header().Set("Access-Control-Allow-Origin", "https://console.example.com")
	h.ServeHTTP(wReplay, reqReplay)
	if called || wReplay.Code != http.StatusUnauthorized || wReplay.Header().Get("Access-Control-Allow-Origin") != "https://console.example.com" {
		t.Fatalf("interactive Bearer replay on RequireBearerOnly must fail 401: called=%v code=%d", called, wReplay.Code)
	}
	if err := json.Unmarshal(wReplay.Body.Bytes(), &env); err != nil || env.Error.Code != "auth.unauthenticated" {
		t.Fatalf("expected auth.unauthenticated on interactive Bearer replay, got %+v (%v)", env, err)
	}

	// 3. Fail-closed when DirectResolver is not wired (must NEVER fall back to interactive Resolver).
	authWithoutDirect := NewModernAuth(interactiveResolver, perms, nil, nil, nil)
	reqNoDirect := httptest.NewRequest(http.MethodGet, "/api/v1/admin/secrets/staging", nil)
	reqNoDirect.Header.Set("Authorization", "Bearer interactive-admin")
	wNoDirect := httptest.NewRecorder()
	authWithoutDirect.RequireBearerOnly("admin.secrets.read", func(w http.ResponseWriter, _ *http.Request, _ access.Principal) {
		t.Error("RequireBearerOnly fell back to interactive SessionResolver without DirectResolver")
		w.WriteHeader(http.StatusOK)
	}).ServeHTTP(wNoDirect, reqNoDirect)
	if wNoDirect.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when DirectResolver is unwired, got %d", wNoDirect.Code)
	}

	// 4. Elevated Bearer without permission must return 403 auth.forbidden and preserve CORS headers!
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/secrets/staging", nil)
	req2.Header.Set("Authorization", "Bearer elevated-user")
	w2 := httptest.NewRecorder()
	w2.Header().Set("Access-Control-Allow-Origin", "https://console.example.com")
	h.ServeHTTP(w2, req2)
	if w2.Code != http.StatusForbidden || w2.Header().Get("Access-Control-Allow-Origin") != "https://console.example.com" {
		t.Fatalf("forbidden: code=%d cors=%q", w2.Code, w2.Header().Get("Access-Control-Allow-Origin"))
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &env); err != nil || env.Error.Code != "auth.forbidden" {
		t.Fatalf("expected auth.forbidden, got %+v (%v)", env, err)
	}

	// 5. Valid elevated Bearer + permission succeeds.
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/secrets/staging", nil)
	req3.Header.Set("Authorization", "Bearer elevated-admin")
	w3 := httptest.NewRecorder()
	h.ServeHTTP(w3, req3)
	if !called || w3.Code != http.StatusOK {
		t.Fatalf("expected 200 and handler invocation, got called=%t code=%d", called, w3.Code)
	}
}

type denyOriginPolicy struct{}

func (denyOriginPolicy) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, true
}
func (denyOriginPolicy) AllowOrigin(context.Context, admission.Class) bool { return false }

type auditSink struct{ events []audit.Event }

func (a *auditSink) Record(_ context.Context, e audit.Event) error {
	a.events = append(a.events, e)
	return nil
}

func TestCookieMutationOriginEnforcementAndBearerExemption(t *testing.T) {
	resolver := access.SessionResolver(func(_ context.Context, tok string) (access.Principal, bool, error) {
		if tok == "valid" {
			return access.Principal{AccountID: "acct-1", UID: 7, SessionID: "s1"}, true, nil
		}
		return access.Principal{}, false, nil
	})
	sink := &auditSink{}
	auth := NewModernAuth(resolver, nil, sink, denyOriginPolicy{}, nil)
	h := auth.RequireSession(func(w http.ResponseWriter, _ *http.Request, _ access.Principal) {
		w.WriteHeader(http.StatusNoContent)
	})

	// Cookie POST with denied origin -> 403 auth.origin_forbidden + audit event
	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/profile", nil)
	req.AddCookie(&http.Cookie{Name: cookie.SessionCookieName, Value: "valid"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden || len(sink.events) != 1 {
		t.Fatalf("expected 403 and 1 audit event, got code=%d events=%d", w.Code, len(sink.events))
	}

	// Bearer POST is exempt from browser cookie origin checks -> 204
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/me/profile", nil)
	req2.Header.Set("Authorization", "Bearer valid")
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, req2)
	if w2.Code != http.StatusNoContent {
		t.Fatalf("expected Bearer POST to succeed with 204, got %d", w2.Code)
	}
}

func TestMutedAndBannedRestrictionsAndBearerOnlyDirectBypass(t *testing.T) {
	future := int64(2000000000000)
	var cachedCalls, directCalls, directPermCalls int
	cachedResolver := access.SessionResolver(func(_ context.Context, tok string) (access.Principal, bool, error) {
		cachedCalls++
		switch tok {
		case "muted":
			return access.Principal{AccountID: "acct-m", UID: 10, SessionID: "sm", MutedUntil: &future}, true, nil
		case "banned":
			return access.Principal{AccountID: "acct-b", UID: 11, SessionID: "sb", BannedUntil: &future}, true, nil
		case "admin":
			return access.Principal{AccountID: "acct-a", UID: 1, SessionID: "sa"}, true, nil
		}
		return access.Principal{}, false, nil
	})
	directResolver := access.DirectSessionResolver(func(_ context.Context, tok string) (access.Principal, bool, error) {
		directCalls++
		if tok == "admin" {
			return access.Principal{AccountID: "acct-a", UID: 1, SessionID: "sa"}, true, nil
		}
		return access.Principal{}, false, nil
	})
	cachedPerm := access.PermissionCheck(func(_ context.Context, _ access.Principal, _ string) (bool, error) {
		return true, nil
	})
	directPerm := access.DirectPermissionCheck(func(_ context.Context, p access.Principal, perm string) (bool, error) {
		directPermCalls++
		return p.UID == 1 && perm == "admin.secrets.read", nil
	})
	auth := NewModernAuthWithOptions(Options{
		Resolver:       cachedResolver,
		DirectResolver: directResolver,
		PermCheck:      cachedPerm,
		DirectPerm:     directPerm,
	})

	// 1. Muted user: RequireSession succeeds (logout/browse/password), RequireActiveSession fails 403 auth.account_muted_until.
	reqMuted := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqMuted.Header.Set("Authorization", "Bearer muted")
	w := httptest.NewRecorder()
	auth.RequireSession(func(w http.ResponseWriter, _ *http.Request, _ access.Principal) { w.WriteHeader(http.StatusNoContent) }).ServeHTTP(w, reqMuted)
	if w.Code != http.StatusNoContent {
		t.Fatalf("muted RequireSession = %d, want 204", w.Code)
	}

	w2 := httptest.NewRecorder()
	auth.RequireActiveSession(func(w http.ResponseWriter, _ *http.Request, _ access.Principal) { w.WriteHeader(http.StatusCreated) }).ServeHTTP(w2, reqMuted)
	var env transport.ErrorEnvelope
	if w2.Code != http.StatusForbidden || json.Unmarshal(w2.Body.Bytes(), &env) != nil || env.Error.Code != "auth.account_muted_until" {
		t.Fatalf("muted RequireActiveSession = %d %+v", w2.Code, env)
	}

	// 2. Banned user: RequireSession fails 403 auth.account_banned_until; Optional degrades to guest (nil principal).
	reqBanned := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	reqBanned.Header.Set("Authorization", "Bearer banned")
	w3 := httptest.NewRecorder()
	auth.RequireSession(func(w http.ResponseWriter, _ *http.Request, _ access.Principal) { w.WriteHeader(http.StatusOK) }).ServeHTTP(w3, reqBanned)
	if w3.Code != http.StatusForbidden || json.Unmarshal(w3.Body.Bytes(), &env) != nil || env.Error.Code != "auth.account_banned_until" {
		t.Fatalf("banned RequireSession = %d %+v", w3.Code, env)
	}

	var optPrincipal *access.Principal
	w4 := httptest.NewRecorder()
	auth.Optional(func(w http.ResponseWriter, _ *http.Request, p *access.Principal) {
		optPrincipal = p
		w.WriteHeader(http.StatusOK)
	}).ServeHTTP(w4, reqBanned)
	if w4.Code != http.StatusOK || optPrincipal != nil {
		t.Fatalf("banned Optional should degrade to guest nil principal, got code=%d p=%+v", w4.Code, optPrincipal)
	}

	// 3. RequireBearerOnly MUST call directResolver + directPerm (never cachedResolver).
	beforeCached := cachedCalls
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/admin/secrets/db", nil)
	reqAdmin.Header.Set("Authorization", "Bearer admin")
	w5 := httptest.NewRecorder()
	auth.RequireBearerOnly("admin.secrets.read", func(w http.ResponseWriter, _ *http.Request, _ access.Principal) {
		w.WriteHeader(http.StatusOK)
	}).ServeHTTP(w5, reqAdmin)
	if w5.Code != http.StatusOK || cachedCalls != beforeCached || directCalls != 1 || directPermCalls != 1 {
		t.Fatalf("RequireBearerOnly direct bypass failed: code=%d cachedDelta=%d direct=%d directPerm=%d", w5.Code, cachedCalls-beforeCached, directCalls, directPermCalls)
	}
}

func TestUnregisteredGuardsPassThrough(t *testing.T) {
	resolver := access.SessionResolver(func(_ context.Context, tok string) (access.Principal, bool, error) {
		if tok == "sess-tok" {
			return access.Principal{AccountID: "acct-1", UID: 1}, true, nil
		}
		return access.Principal{}, false, nil
	})
	auth := NewModernAuthWithOptions(Options{Resolver: resolver})

	p := access.Principal{AccountID: "acct-1", UID: 1, AuthMethod: access.AuthBearer}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/test", nil)
	w := httptest.NewRecorder()
	if !auth.RequireScope(w, req, p, "videos:write") {
		t.Fatal("Bearer session must pass RequireScope")
	}
	if !auth.RequireCapability(w, req, p, "danmaku") {
		t.Fatal("nil CapabilityGuard must pass through")
	}
	if !auth.RequireCaptcha(w, req, "register", "192.0.2.1", "acct-1") {
		t.Fatal("nil CaptchaGuard must pass through")
	}
	if !auth.RequireLevel(w, req, p, "comment.post") {
		t.Fatal("nil LevelGuard must pass through")
	}

	// PAT prefix without registered PATResolver is rejected (401).
	reqPAT := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	reqPAT.Header.Set("Authorization", "Bearer dk_pat_unknown")
	wPAT := httptest.NewRecorder()
	auth.RequireSession(func(w http.ResponseWriter, _ *http.Request, _ access.Principal) {
		w.WriteHeader(http.StatusOK)
	}).ServeHTTP(wPAT, reqPAT)
	if wPAT.Code != http.StatusUnauthorized {
		t.Fatalf("PAT without resolver = %d, want 401", wPAT.Code)
	}
}

func TestPATCapabilityCaptchaAndLevelGuardsAllowAndDeny(t *testing.T) {
	exp := int64(1900000000000)
	patResolver := access.PATResolver(func(_ context.Context, raw string) (access.Principal, bool, error) {
		switch raw {
		case "dk_pat_readonly":
			return access.Principal{AccountID: "acct-pat", UID: 42, TokenID: "pat-1", ScopeList: "videos:read profile:read"}, true, nil
		case "dk_pat_star":
			return access.Principal{AccountID: "acct-pat", UID: 42, TokenID: "pat-2", ScopeList: "*"}, true, nil
		}
		return access.Principal{}, false, nil
	})
	capGuard := access.CapabilityGuard(func(_ context.Context, accountID, capability string) (access.CapabilityDecision, error) {
		if accountID == "acct-pat" && capability == "danmaku" {
			return access.CapabilityDecision{Allowed: false, Reason: "spam", ExpiresAt: &exp}, nil
		}
		return access.CapabilityDecision{Allowed: true}, nil
	})
	captchaGuard := access.CaptchaGuard(func(_ context.Context, action, remotePeer, accountID, token string) (bool, bool, error) {
		if action == "comment" {
			return token == "valid-captcha", true, nil
		}
		return true, false, nil
	})
	levelGuard := access.LevelGuard(func(_ context.Context, accountID, action string) (bool, int, int, error) {
		if action == "danmaku.advanced" {
			return false, 3, 1, nil
		}
		return true, 1, 1, nil
	})

	auth := NewModernAuthWithOptions(Options{
		Resolver: func(context.Context, string) (access.Principal, bool, error) {
			return access.Principal{}, false, nil
		},
		PATResolver:     patResolver,
		CapabilityGuard: capGuard,
		CaptchaGuard:    captchaGuard,
		LevelGuard:      levelGuard,
	})

	// 1. PAT authentication + RequireScope allow & deny (with zh-Hans localization).
	var resolved access.Principal
	req := httptest.NewRequest(http.MethodPost, "/api/v1/videos", nil)
	req.Header.Set("Authorization", "Bearer dk_pat_readonly")
	req = req.WithContext(transport.Route{PATScope: "videos:read"}.Dispatch(req.Context()))
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans", "en"}))
	w := httptest.NewRecorder()
	auth.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		resolved = p
		if !auth.RequireScope(w, r, p, "videos:read") {
			t.Error("expected videos:read scope to pass")
			return
		}
		if auth.RequireScope(w, r, p, "videos:write") {
			t.Error("expected videos:write scope to fail")
			return
		}
	}).ServeHTTP(w, req)
	var env transport.ErrorEnvelope
	if resolved.AuthMethod != access.AuthPAT || resolved.TokenID != "pat-1" {
		t.Fatalf("unexpected PAT principal: %+v", resolved)
	}
	if w.Code != http.StatusForbidden || json.Unmarshal(w.Body.Bytes(), &env) != nil || env.Error.Code != "auth.scope_forbidden" || w.Header().Get("Content-Language") != "zh-Hans" {
		t.Fatalf("scope denial = code %d lang %q env %+v", w.Code, w.Header().Get("Content-Language"), env)
	}

	for _, tc := range []struct {
		token, scope, path string
		want               int
	}{
		{"dk_pat_readonly", "videos:read", "/api/v1/videos", 200},
		{"dk_pat_readonly", "videos:write", "/api/v1/videos", 403},
		{"dk_pat_star", "videos:read", "/api/v1/videos", 403},
		{"dk_pat_readonly", "videos:read", "/api/v1/admin/videos", 403},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.Header.Set("Authorization", "Bearer "+tc.token)
		r = r.WithContext(transport.Route{Path: tc.path, PATScope: tc.scope}.Dispatch(r.Context()))
		rec := httptest.NewRecorder()
		auth.Optional(func(w http.ResponseWriter, _ *http.Request, p *access.Principal) {
			if p == nil || p.AuthMethod != access.AuthPAT {
				t.Error("lost PAT")
			}
			w.WriteHeader(200)
		}).ServeHTTP(rec, r)
		if rec.Code != tc.want {
			t.Errorf("%+v = %d", tc, rec.Code)
		}
	}

	// 2. CapabilityGuard allow & deny.
	wCapOK := httptest.NewRecorder()
	if !auth.RequireCapability(wCapOK, req, resolved, "comment") {
		t.Fatal("expected comment capability to pass")
	}
	wCapDeny := httptest.NewRecorder()
	if auth.RequireCapability(wCapDeny, req, resolved, "danmaku") {
		t.Fatal("expected danmaku capability to be denied")
	}
	if wCapDeny.Code != http.StatusForbidden || json.Unmarshal(wCapDeny.Body.Bytes(), &env) != nil || env.Error.Code != "auth.capability_restricted" {
		t.Fatalf("capability denial = %d %+v", wCapDeny.Code, env)
	}

	// 3. CaptchaGuard allow (not required), deny (missing/bad X-Captcha-Token), allow (valid header).
	wCapNotReq := httptest.NewRecorder()
	if !auth.RequireCaptcha(wCapNotReq, req, "browse", "192.0.2.1", resolved.AccountID) {
		t.Fatal("expected non-required captcha action to pass")
	}
	wCapMiss := httptest.NewRecorder()
	if auth.RequireCaptcha(wCapMiss, req, "comment", "192.0.2.1", resolved.AccountID) {
		t.Fatal("expected missing X-Captcha-Token to be rejected")
	}
	if wCapMiss.Code != http.StatusForbidden || json.Unmarshal(wCapMiss.Body.Bytes(), &env) != nil || env.Error.Code != "auth.captcha_required" {
		t.Fatalf("captcha denial = %d %+v", wCapMiss.Code, env)
	}
	reqWithCaptcha := httptest.NewRequest(http.MethodPost, "/api/v1/comments", nil)
	reqWithCaptcha.Header.Set("X-Captcha-Token", "valid-captcha")
	wCapPass := httptest.NewRecorder()
	if !auth.RequireCaptcha(wCapPass, reqWithCaptcha, "comment", "192.0.2.1", resolved.AccountID) {
		t.Fatal("expected valid X-Captcha-Token to pass")
	}

	// 4. LevelGuard allow & deny.
	wLvlOK := httptest.NewRecorder()
	if !auth.RequireLevel(wLvlOK, req, resolved, "comment.post") {
		t.Fatal("expected comment.post level check to pass")
	}
	wLvlDeny := httptest.NewRecorder()
	if auth.RequireLevel(wLvlDeny, req, resolved, "danmaku.advanced") {
		t.Fatal("expected danmaku.advanced level check to fail")
	}
	if wLvlDeny.Code != http.StatusForbidden || json.Unmarshal(wLvlDeny.Body.Bytes(), &env) != nil || env.Error.Code != "auth.level_insufficient" {
		t.Fatalf("level denial = %d %+v", wLvlDeny.Code, env)
	}
}

func TestUndeclaredPATNeverReachesHandler(t *testing.T) {
	resolve := func(context.Context, string) (access.Principal, bool, error) {
		return access.Principal{AccountID: "admin", ScopeList: "profile:read *"}, true, nil
	}
	auth := NewModernAuthWithOptions(Options{PATResolver: resolve, Resolver: resolve, PermCheck: func(context.Context, access.Principal, string) (bool, error) {
		t.Error("PAT reached RBAC")
		return true, nil
	}})
	handler := func(w http.ResponseWriter, _ *http.Request, _ access.Principal) { w.WriteHeader(204) }
	for name, h := range map[string]http.HandlerFunc{
		"optional": auth.Optional(func(w http.ResponseWriter, _ *http.Request, _ *access.Principal) { w.WriteHeader(204) }),
		"session":  auth.RequireSession(handler),
		"active":   auth.RequireActiveSession(handler),
		"rbac":     auth.RequirePermission("admin.users.read", handler),
		"direct":   auth.RequireBearerOnly("", handler),
	} {
		req := httptest.NewRequest("GET", "/api/v1/me", nil)
		req.Header.Set("Authorization", "Bearer dk_pat_readonly")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 403 && !(name == "direct" && w.Code == 401) {
			t.Errorf("%s returned %d", name, w.Code)
		}
	}
	p := access.Principal{AuthMethod: access.AuthPAT, ScopeList: "profile:read *"}
	if p.HasScope("") || p.HasScope("videos:write") || p.HasScope("*") {
		t.Error("empty or wildcard scope authorized")
	}
}

type denyOpenAPIPolicy struct {
	openAPICalls int
}

func (p *denyOpenAPIPolicy) Begin(_ context.Context, class admission.Class, _ admission.Subject) (func(), bool) {
	if class == admission.OpenAPI {
		p.openAPICalls++
		return func() {}, false
	}
	return func() {}, true
}

func (*denyOpenAPIPolicy) AllowOrigin(context.Context, admission.Class) bool { return true }

func TestPATPreDBRejectionAndAdmissionOrder(t *testing.T) {
	resolverCalls := 0
	resolve := func(context.Context, string) (access.Principal, bool, error) {
		resolverCalls++
		return access.Principal{AccountID: "acct-1", TokenID: "pat-1", ScopeList: "videos:read"}, true, nil
	}
	pol := &denyOpenAPIPolicy{}
	auth := NewModernAuthWithOptions(Options{
		PATResolver: resolve,
		Resolver:    resolve,
		Policy:      pol,
	})
	handler := func(w http.ResponseWriter, _ *http.Request, _ access.Principal) { w.WriteHeader(204) }

	// 1. Disallowed route (no PATScope) must reject before calling PATResolver.
	reqNoScope := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	reqNoScope.Header.Set("Authorization", "Bearer dk_pat_secret_12345")
	wNoScope := httptest.NewRecorder()
	auth.RequireSession(handler).ServeHTTP(wNoScope, reqNoScope)
	if wNoScope.Code != http.StatusForbidden {
		t.Fatalf("undeclared PAT route = %d, want 403", wNoScope.Code)
	}
	if resolverCalls != 0 {
		t.Fatalf("PATResolver called %d times on undeclared route, want 0", resolverCalls)
	}

	// 2. Scoped PAT route denied by OpenAPI admission must throttle before calling PATResolver.
	reqScoped := httptest.NewRequest(http.MethodGet, "/api/v1/videos", nil)
	reqScoped.Header.Set("Authorization", "Bearer dk_pat_random_invalid_flood")
	reqScoped = reqScoped.WithContext(transport.Route{Path: "/api/v1/videos", PATScope: "videos:read"}.Dispatch(reqScoped.Context()))
	wScoped := httptest.NewRecorder()
	auth.RequireSession(handler).ServeHTTP(wScoped, reqScoped)
	if wScoped.Code != http.StatusTooManyRequests {
		t.Fatalf("throttled PAT route = %d, want 429", wScoped.Code)
	}
	if resolverCalls != 0 || pol.openAPICalls == 0 {
		t.Fatalf("expected OpenAPI admission gate before PATResolver: resolverCalls=%d openAPICalls=%d", resolverCalls, pol.openAPICalls)
	}
}
