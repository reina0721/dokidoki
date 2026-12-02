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
	v, err := sessionguard.Register(i, i)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func Cookies(t *testing.T) api.CookiePolicy {
	t.Helper()
	v, err := sessionguard.RegisterCookies("")
	if err != nil {
		t.Fatal(err)
	}
	return v
}
