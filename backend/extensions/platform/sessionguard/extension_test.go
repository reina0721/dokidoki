package sessionguard_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/api"
)

func TestEachDecisionUsesItsSelectedProof(t *testing.T) {
	want := api.Subject{UUID: "member"}
	unavailable := errors.New("permission storage unavailable")
	var calls int
	sessions, paths := sessionguard.NewSessions(), sessionguard.NewPaths()
	if err := sessions.AddSession(func(ctx context.Context, s api.Subject, token string) (bool, error) {
		calls++
		return ctx == t.Context() && s == want && token == "fixture", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := paths.AddPath(func(ctx context.Context, s api.Subject, path string) (bool, error) {
		calls++
		if ctx != t.Context() || s != want || path != "/feed/following" {
			t.Fatal("lost path decision input")
		}
		return false, unavailable
	}); err != nil {
		t.Fatal(err)
	}
	p, err := sessionguard.BindProofs(sessionguard.ProofInputs{Sessions: sessions, Paths: paths})
	if err != nil {
		t.Fatal(err)
	}
	if allow, err := p.AllowedPath(t.Context(), want, "/feed/following"); allow || !errors.Is(err, unavailable) || calls != 1 {
		t.Fatal("path failure must remain distinct from session verification")
	}
	if valid, err := p.ValidSession(t.Context(), want, "fixture"); !valid || err != nil || calls != 2 {
		t.Fatal("session proof was not delegated")
	}
	if _, err = sessionguard.BindProofs(sessionguard.ProofInputs{}); err == nil {
		t.Fatal("missing proofs were accepted")
	}
}
