package guard

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/subject"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type authStoreStub struct {
	allowed, valid            bool
	permissionErr, sessionErr error
	path, token               string
	subject                   subject.AccountSubject
}

type guardAudit func(context.Context, audit.Event) error

func (f guardAudit) Record(ctx context.Context, e audit.Event) error { return f(ctx, e) }

func TestGuardAuditsOnlyFinalDenialsWithUnknownActor(t *testing.T) {
	for _, tc := range []struct {
		name, creds, action string
		identity            authStoreStub
		byUID               bool
		outcome             audit.Outcome
	}{
		{"absent", "", "guard.path", authStoreStub{}, false, audit.Denied},
		{"unparsed UID", "uid=private", "guard.path", authStoreStub{}, true, audit.Denied},
		{"untrusted UUID", "uuid=private; token=stale", "guard.path", authStoreStub{}, false, audit.Denied},
		{"path provider failure", "uuid=private", "guard.path", authStoreStub{permissionErr: context.DeadlineExceeded}, false, audit.Failed},
		{"missing token", "uuid=private", "guard.session", authStoreStub{allowed: true}, false, audit.Denied},
		{"invalid token", "uuid=private; token=stale", "guard.session", authStoreStub{allowed: true}, false, audit.Denied},
		{"session provider failure", "uuid=private; token=stale", "guard.session", authStoreStub{allowed: true, sessionErr: context.Canceled}, false, audit.Failed},
		{"proof succeeded", "uuid=real; token=valid", "", authStoreStub{allowed: true, valid: true}, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := operation.Info{Owner: "unmatched-entry", Name: "private-header", CorrelationID: operation.NewCorrelationID()}
			r := httptest.NewRequestWithContext(transport.BeginRequest(t.Context(), id), "GET", "/private/path", nil)
			r.Header.Set("Cookie", tc.creds)
			n := 0
			a := NewAuditedAuth(&tc.identity, guardAudit(func(ctx context.Context, e audit.Event) error {
				n++
				got, _ := operation.From(ctx)
				if got != id || e.Action.String() != tc.action || e.Outcome != tc.outcome || e.Actor.String() != "" || e.Object.String() != "" {
					t.Fatal("retained an unverified identity or misattributed an authorization decision")
				}
				return audit.ErrUnconfirmed
			}))
			action := false
			a.Protect(tc.byUID, func(http.ResponseWriter) {}, func(http.ResponseWriter, *http.Request, subject.AccountSubject) (func(), bool) {
				return func() { action = true }, true
			}).ServeHTTP(httptest.NewRecorder(), r)
			if tc.action == "" && (!action || n != 0) || tc.action != "" && (action || n != 1) {
				t.Fatal("guard changed execution or repeated a denial")
			}
		})
	}
}

func (s *authStoreStub) AllowedPath(_ context.Context, subject subject.AccountSubject, path string) (bool, error) {
	s.subject, s.path = subject, path
	return s.allowed, s.permissionErr
}

func (s *authStoreStub) ValidSession(_ context.Context, subject subject.AccountSubject, token string) (bool, error) {
	s.token = token
	return s.valid && subject == s.subject, s.sessionErr
}

func TestProtect(t *testing.T) {
	const path = "/rbac/getRbacRole"
	tests := []struct {
		name           string
		cookie         string
		store          authStoreStub
		status         int
		body           string
		lookup, verify bool
	}{
		{"no cookies", "", authStoreStub{}, 500, "用户执行 RBAC 鉴权时失败，未提供 UUID 或 UID", false, false},
		{"UID cannot replace UUID", "uid=7; token=old", authStoreStub{}, 500, "用户执行 RBAC 鉴权时失败，未提供 UUID 或 UID", false, false},
		{"not allowed", "uuid=actor; token=old", authStoreStub{valid: true}, 403, "用户 UUID: actor 在访问 " + path + " 的权限不足，或者用户不存在", true, false},
		{"permission lookup error", "uuid=actor; token=old", authStoreStub{permissionErr: errors.New("db unavailable")}, 500, "用户执行 RBAC 鉴权时出现错误，未知错误", true, false},
		{"UUID alone", "uuid=actor", authStoreStub{allowed: true}, 200, "获取 RBAC 角色失败，用户 Token 校验未通过", true, false},
		{"stale session", "uuid=actor; token=old", authStoreStub{allowed: true}, 200, "获取 RBAC 角色失败，用户 Token 校验未通过", true, true},
		{"session lookup error", "uuid=actor; token=old", authStoreStub{allowed: true, valid: true, sessionErr: errors.New("db unavailable")}, 200, "获取 RBAC 角色失败，用户 Token 校验未通过", true, true},
		{"authorized", "uid=99; uuid=actor; token=current; email=user@example.test", authStoreStub{allowed: true, valid: true}, 201, "actor", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := func(w http.ResponseWriter, _ *http.Request, subject subject.AccountSubject) {
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w, subject.UUID)
			}
			reject := func(w http.ResponseWriter) {
				_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": "获取 RBAC 角色失败，用户 Token 校验未通过"})
			}
			req := httptest.NewRequest(http.MethodGet, path+"?unrelated=1", nil)
			req.Header.Set("Cookie", tt.cookie)
			w := httptest.NewRecorder()
			w.Header().Set("Access-Control-Allow-Origin", "https://console.example")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			NewAuth(&tt.store).Guard(ByUUID, reject, next).ServeHTTP(w, req)
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
			if tt.status == http.StatusOK {
				var body map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["success"] != false || body["message"] != tt.body || len(body) != 2 {
					t.Fatalf("unexpected business failure %s", w.Body.String())
				}
			} else if w.Body.String() != tt.body {
				t.Fatalf("body = %q, want %q", w.Body.String(), tt.body)
			}
			if tt.status >= 400 && w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
				t.Fatalf("non-text RBAC denial")
			}
			if (w.Header().Get("Access-Control-Allow-Origin") != "") != (tt.status < 400) || (w.Header().Get("Access-Control-Allow-Credentials") != "") != (tt.status < 400) {
				t.Error("only early RBAC rejection should clear credentialed CORS headers")
			}
			if tt.lookup && (tt.store.path != path || tt.store.subject.UUID != "actor" || tt.store.subject.UID != nil) {
				t.Errorf("permission check used subject %+v, path %q", tt.store.subject, tt.store.path)
			}
			if !tt.lookup && tt.store.path != "" || (tt.store.token != "") != tt.verify {
				t.Error("unexpected identity lookup")
			}
			if len(w.Header().Values("Set-Cookie")) != 0 {
				t.Error("an authorization response changed cookies")
			}
		})
	}
}

func TestProtectUID(t *testing.T) {
	const path = "/video/tus"
	tests := []struct {
		name, cookies  string
		allowed, valid bool
		status         int
		uid            int64
		verify         bool
	}{
		{"UUID cannot replace UID", "uuid=other; token=current", true, true, 403, -1, false},
		{"invalid UID", "uid=not-numeric; uuid=other; token=current", true, true, 403, -1, false},
		{"unsafe integer", "uid=9007199254740992; token=current", true, true, 403, -1, false},
		{"negative UID", "uid=-1; token=current", true, true, 403, -1, false},
		{"path denied", "uid=7; token=current", false, true, 403, 7, false},
		{"missing token", "uid=7; uuid=other", true, true, 500, 7, false},
		{"expired token", "uid=7; token=old", true, false, 500, 7, true},
		{"UID zero", "uid=0; token=current", true, true, 204, 0, true},
		{"numeric prefix", "uid=+007abc; uuid=other; token=current", true, true, 204, 7, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &authStoreStub{allowed: tt.allowed, valid: tt.valid}
			next := func(w http.ResponseWriter, _ *http.Request, session subject.AccountSubject) {
				if session.UID == nil || *session.UID != tt.uid || session.UUID != "" {
					t.Fatal("handler received unverified identity")
				}
				w.WriteHeader(http.StatusNoContent)
			}
			req := httptest.NewRequest(http.MethodPost, path+"?uuid=other", nil)
			req.Header.Set("Cookie", tt.cookies)
			w := httptest.NewRecorder()
			NewAuth(store).Guard(ByUID, func(w http.ResponseWriter) { w.WriteHeader(500) }, next).ServeHTTP(w, req)
			if w.Code != tt.status || (store.token != "") != tt.verify {
				t.Fatalf("status = %d, token lookup = %v", w.Code, store.token != "")
			}
			if tt.uid < 0 {
				if store.path != "" {
					t.Fatalf("invalid UID reached permission lookup")
				}
			} else if store.path != path || store.subject.UID == nil || *store.subject.UID != tt.uid || store.subject.UUID != "" {
				t.Error("permission lookup did not use the selected numeric subject and exact path")
			}
		})
	}
}

func TestProtectAfter(t *testing.T) {
	const path = "/rbac/createRbacRole"
	for _, tt := range []struct {
		name              string
		allowed, okInput  bool
		valid             bool
		wantStatus        int
		wantPreflight     bool
		wantSessionLookup bool
	}{
		{"permission first", false, false, false, 403, false, false},
		{"input rejection before stale session", true, false, false, 422, true, false},
		{"stale session before handler", true, true, false, 200, true, true},
		{"valid request", true, true, true, 204, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &authStoreStub{allowed: tt.allowed, valid: tt.valid}
			preflightCalled := false
			preflight := func(w http.ResponseWriter, r *http.Request) (string, bool) {
				preflightCalled = true
				if store.path != path || store.token != "" {
					t.Fatal("preflight must run between path permission and session verification")
				}
				if !tt.okInput {
					w.WriteHeader(http.StatusUnprocessableEntity)
					return "", false
				}
				return "prepared body", true
			}
			next := func(w http.ResponseWriter, _ *http.Request, subject subject.AccountSubject, input string) {
				if subject.UUID != "actor" || input != "prepared body" {
					t.Fatal("protected handler needs both verified session and validated input")
				}
				w.WriteHeader(http.StatusNoContent)
			}
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, path, nil)
			req.Header.Set("Cookie", "uuid=actor; token=candidate")
			Guard(NewAuth(store), ByUUID, func(w http.ResponseWriter) { w.WriteHeader(200) }, preflight, next).ServeHTTP(w, req)
			if w.Code != tt.wantStatus || preflightCalled != tt.wantPreflight || (store.token != "") != tt.wantSessionLookup {
				t.Fatalf("status = %d, preflight = %v, session lookup = %v", w.Code, preflightCalled, store.token != "")
			}
		})
	}
}

func TestProviderFailureKeepsRejectionWireAndCause(t *testing.T) {
	for _, tc := range []struct {
		name    string
		store   authStoreStub
		status  int
		message string
		result  transport.Result
	}{
		{"path deadline", authStoreStub{permissionErr: context.DeadlineExceeded}, 500, "用户执行 RBAC 鉴权时出现错误，未知错误", transport.TimedOut},
		{"path dependency", authStoreStub{permissionErr: errors.New("synthetic private failure")}, 500, "用户执行 RBAC 鉴权时出现错误，未知错误", transport.DependencyFailure},
		{"token canceled", authStoreStub{allowed: true, sessionErr: context.Canceled}, 200, "rejected", transport.Canceled},
		{"token stale", authStoreStub{allowed: true}, 200, "rejected", transport.BusinessFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := transport.BeginRequest(t.Context(), operation.Info{})
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/protected", nil)
			r.Header.Set("Cookie", "uuid=actor; token=present")
			w := httptest.NewRecorder()
			NewAuth(&tc.store).Guard(ByUUID, func(w http.ResponseWriter) { _, _ = io.WriteString(w, "rejected") },
				func(http.ResponseWriter, *http.Request, subject.AccountSubject) { t.Fatal("unexpected action") }).ServeHTTP(w, r)
			result, _ := transport.RequestResult(ctx)
			if w.Code != tc.status || w.Body.String() != tc.message || result != tc.result {
				t.Fatalf("unexpected rejection status %d, result %d", w.Code, result)
			}
		})
	}
}
