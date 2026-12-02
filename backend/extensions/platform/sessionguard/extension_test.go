package sessionguard_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/api"
)

type permission func(context.Context, api.Subject, string) (bool, error)

func (f permission) AllowedPath(ctx context.Context, s api.Subject, path string) (bool, error) {
	return f(ctx, s, path)
}

type session func(context.Context, api.Subject, string) (bool, error)

func (f session) ValidSession(ctx context.Context, s api.Subject, token string) (bool, error) {
	return f(ctx, s, token)
}

func TestEachDecisionUsesItsSelectedProof(t *testing.T) {
	want := api.Subject{UUID: "member"}
	unavailable := errors.New("permission storage unavailable")
	var calls int
	p, err := sessionguard.Register(session(func(ctx context.Context, s api.Subject, token string) (bool, error) {
		calls++
		return ctx == t.Context() && s == want && token == "fixture", nil
	}), permission(func(ctx context.Context, s api.Subject, path string) (bool, error) {
		calls++
		if ctx != t.Context() || s != want || path != "/feed/following" {
			t.Fatal("lost path decision input")
		}
		return false, unavailable
	}))
	if err != nil {
		t.Fatal(err)
	}
	if allow, err := p.AllowedPath(t.Context(), want, "/feed/following"); allow || !errors.Is(err, unavailable) || calls != 1 {
		t.Fatal("path failure must remain distinct from session verification")
	}
	if valid, err := p.ValidSession(t.Context(), want, "fixture"); !valid || err != nil || calls != 2 {
		t.Fatal("session proof was not delegated")
	}
	if _, err = sessionguard.Register(nil, nil); err == nil {
		t.Fatal("missing proofs were accepted")
	}
}
