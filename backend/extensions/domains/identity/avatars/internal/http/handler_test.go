package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type stubGuard struct{ principal access.Principal }

func (g stubGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}
func (g stubGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}

type stubSigner struct {
	url, key string
	err      error
}

func (s stubSigner) AvatarUpload(context.Context, int64) (string, string, error) {
	return s.url, s.key, s.err
}

type denyPolicy struct{}

func (denyPolicy) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, false
}
func (denyPolicy) AllowOrigin(context.Context, admission.Class) bool { return true }

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}})
}
func (stubResponder) Decode(http.ResponseWriter, *http.Request, any) bool { return true }

func TestAvatarUploadSessionHandler(t *testing.T) {
	g := stubGuard{principal: access.Principal{AccountID: "0194f000-0000-7000-8000-000000000001", UID: 7}}

	// 1. Success returns 201 Created + Cache-Control: no-store + clean UploadGrant.
	h := Handler(g, stubSigner{url: "https://upload.example/1", key: "avatar-7-abc"}, stubResponder{}, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/avatars/upload-sessions", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusCreated || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), `"uploadUrl":"https://upload.example/1"`) {
		t.Fatalf("201 response: code=%d cc=%q body=%s", w.Code, w.Header().Get("Cache-Control"), w.Body.String())
	}

	// 2. Denied admission returns localized 429 avatars.signing_denied.
	hDeny := Handler(g, stubSigner{}, stubResponder{}, denyPolicy{})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/avatars/upload-sessions", nil)
	req2 = req2.WithContext(transport.WithAcceptedLocales(req2.Context(), []string{"zh-Hans", "en"}))
	w2 := httptest.NewRecorder()
	hDeny.ServeHTTP(w2, req2)
	if w2.Code != http.StatusTooManyRequests || w2.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(w2.Body.String(), `"avatars.signing_denied"`) {
		t.Fatalf("429 response: code=%d lang=%q body=%s", w2.Code, w2.Header().Get("Content-Language"), w2.Body.String())
	}

	// 3. Provider failure returns 503 avatars.signing_failed without leaking cause.
	hFail := Handler(g, stubSigner{err: errors.New("upstream secret")}, stubResponder{}, nil)
	w3 := httptest.NewRecorder()
	hFail.ServeHTTP(w3, httptest.NewRequest(http.MethodPost, "/api/v1/avatars/upload-sessions", nil))
	if w3.Code != http.StatusServiceUnavailable || strings.Contains(w3.Body.String(), "upstream secret") || !strings.Contains(w3.Body.String(), `"avatars.signing_failed"`) {
		t.Fatalf("503 response: code=%d body=%s", w3.Code, w3.Body.String())
	}
}
