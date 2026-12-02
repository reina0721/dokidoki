package guard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/subject"
)

type deniedOrigin struct {
	admission.Policy
	calls int
}

func (o *deniedOrigin) AllowOrigin(_ context.Context, c admission.Class) bool {
	if c != admission.Guarded {
		panic("unexpected origin scope")
	}
	o.calls++
	return false
}

func TestOriginChecksOnlyDeclaredWritesAfterGuardProof(t *testing.T) {
	for _, tc := range []struct {
		name, method, creds          string
		mutation, path, valid, input bool
		wantAction, wantOrigin       bool
	}{
		{"path first", "POST", "uuid=actor; token=secret", true, false, true, true, false, false},
		{"invalid input first", "POST", "uuid=actor; token=secret", true, true, true, false, false, false},
		{"stale session first", "POST", "uuid=actor; token=old", true, true, false, true, false, false},
		{"declared write", "GET", "uuid=actor; token=secret", true, true, true, true, false, true},
		{"POST read", "POST", "uuid=actor; token=secret", false, true, true, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := new(deniedOrigin)
			a := NewPolicyAuth(&authStoreStub{allowed: tc.path, valid: tc.valid}, nil, p)
			var called bool
			var h http.Handler = a.Protect(false, func(http.ResponseWriter) {}, func(http.ResponseWriter, *http.Request, subject.AccountSubject) (func(), bool) {
				return func() { called = true }, tc.input
			})
			if tc.mutation {
				h = transport.CookieMutation(h)
			}
			r := httptest.NewRequest(tc.method, "/", nil)
			r.Header.Set("Cookie", tc.creds)
			h.ServeHTTP(httptest.NewRecorder(), r)
			if called != tc.wantAction || (p.calls == 1) != tc.wantOrigin {
				t.Fatal("origin decision changed guard order or misclassified the operation")
			}
		})
	}
}
