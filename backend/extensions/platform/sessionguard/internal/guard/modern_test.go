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

func TestRequireBearerOnlyRejectsCookiesAndPreservesCORS(t *testing.T) {
	resolver := access.SessionResolver(func(_ context.Context, tok string) (access.Principal, bool, error) {
		if tok == "valid-admin" {
			return access.Principal{AccountID: "0194f000-0000-7000-8000-000000000001", UID: 1, SessionID: "s1"}, true, nil
		}
		if tok == "valid-user" {
			return access.Principal{AccountID: "0194f000-0000-7000-8000-000000000002", UID: 2, SessionID: "s2"}, true, nil
		}
		return access.Principal{}, false, nil
	})
	perms := access.PermissionCheck(func(_ context.Context, p access.Principal, perm string) (bool, error) {
		return p.UID == 1 && perm == "admin.secrets.read", nil
	})
	auth := NewModernAuth(resolver, perms, nil, nil, nil)

	var called bool
	h := auth.RequireBearerOnly("admin.secrets.read", func(w http.ResponseWriter, _ *http.Request, p access.Principal) {
		called = true
		if p.AuthMethod != access.AuthBearer || p.UID != 1 {
			t.Errorf("unexpected principal %+v", p)
		}
		w.WriteHeader(http.StatusOK)
	})

	// 1. Cookie-only request must return 401 auth.bearer_required and preserve CORS headers!
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/secrets/staging", nil)
	req.AddCookie(&http.Cookie{Name: cookie.SessionCookieName, Value: "valid-admin"})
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

	// 2. Bearer without permission must return 403 auth.forbidden and preserve CORS headers!
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/secrets/staging", nil)
	req2.Header.Set("Authorization", "Bearer valid-user")
	w2 := httptest.NewRecorder()
	w2.Header().Set("Access-Control-Allow-Origin", "https://console.example.com")
	h.ServeHTTP(w2, req2)
	if w2.Code != http.StatusForbidden || w2.Header().Get("Access-Control-Allow-Origin") != "https://console.example.com" {
		t.Fatalf("forbidden: code=%d cors=%q", w2.Code, w2.Header().Get("Access-Control-Allow-Origin"))
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &env); err != nil || env.Error.Code != "auth.forbidden" {
		t.Fatalf("expected auth.forbidden, got %+v (%v)", env, err)
	}

	// 3. Valid Bearer + permission succeeds.
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/secrets/staging", nil)
	req3.Header.Set("Authorization", "Bearer valid-admin")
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
