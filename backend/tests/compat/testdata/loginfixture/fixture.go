// Package loginfixture captures the real account route with unavailable account data.
package loginfixture

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts"
	"net/http"
	"testing"
)

type sink struct{ login http.Handler }

func (s *sink) AddRoute(r transport.Route) error {
	if r.Method == http.MethodPost && r.Path == "/user/login" {
		s.login = r.Handle
	}
	return nil
}
func NilAccounts(t *testing.T, json accounts.JSON) http.Handler {
	t.Helper()
	s := new(sink)
	if err := accounts.BindHTTPSources(accounts.HTTPInputs{Routes: s, JSON: json}); err != nil {
		t.Fatal(err)
	}
	if s.login == nil {
		t.Fatal("login route absent")
	}
	return s.login
}
