package upload

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"testing"
)

type fixture struct {
	token  string
	active bool
	calls  int
}

func (f *fixture) ValidSession(_ context.Context, subject Subject, token string) (bool, error) {
	return subject.UID != nil && *subject.UID == 7 && token == f.token, nil
}
func (*fixture) AllowOrigin(context.Context, admission.Class) bool { return true }
func (f *fixture) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	f.active = true
	return func() { f.active = false }, true
}
func (f *fixture) AvatarUpload(context.Context, int64) (string, string, error) {
	f.calls++
	return "signed", "name", nil
}
func TestUploadSignsOnceForVerifiedSubject(t *testing.T) {
	f := &fixture{token: "session"}
	id := int64(7)
	for _, tc := range []struct {
		token string
		want  Decision
	}{{"", InvalidCredentials}, {"stale", SessionDenied}, {"session", Ready}} {
		Prepare(t.Context(), f, f, f, &id, tc.token, func(r Result) {
			if r.Decision != tc.want || f.active != (tc.want == Ready) {
				t.Fatal("incorrect signing decision or lease lifetime")
			}
			if r.Decision == Ready && (r.URL != "signed" || r.Filename != "name") {
				t.Fatal("provider credentials lost")
			}
		})
		if f.active {
			t.Fatal("unreleased signing slot")
		}
	}
	if f.calls != 1 {
		t.Fatal("unexpected signature count", f.calls)
	}
}
