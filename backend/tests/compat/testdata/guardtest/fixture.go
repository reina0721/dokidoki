// Package guardtest binds a selected route policy to the supplied test proofs.
package guardtest

import (
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/api"
	"testing"
)

type Identity = api.IdentityStore

func Auth(t *testing.T, i Identity) *api.Auth {
	t.Helper()
	sessions, paths := sessionguard.NewSessions(), sessionguard.NewPaths()
	if err := sessions.AddSession(i.ValidSession); err != nil {
		t.Fatal(err)
	}
	if err := paths.AddPath(i.AllowedPath); err != nil {
		t.Fatal(err)
	}
	v, err := sessionguard.BindProofs(sessionguard.ProofInputs{Sessions: sessions, Paths: paths})
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func Cookies(t *testing.T) api.CookiePolicy {
	t.Helper()
	v, err := sessionguard.BindCookies(sessionguard.CookieInputs{})
	if err != nil {
		t.Fatal(err)
	}
	return v
}
