// Package principals binds the real account provider to an isolated test database.
package principals

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	accounts "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"testing"
)

type Backend interface {
	api.Database
	transaction.Transactor
	accounts.DocumentReader
}

type Access struct {
	api.Subjects
	api.SessionLock
	api.Roles
	api.RoleSource
	api.ProfileProjection
	api.Factors
	api.CredentialStore
}

func New(t *testing.T, base Backend) Access {
	t.Helper()
	sub, roles, projection, err := accounts.RegisterSubject(base, base)
	if err != nil {
		t.Fatal(err)
	}
	creds, factors, _, grants, locks, _, err := accounts.RegisterStore(base, base)
	if err != nil {
		t.Fatal(err)
	}
	return Access{Subjects: sub, SessionLock: locks, RoleSource: roles, ProfileProjection: projection, Roles: grants, Factors: factors, CredentialStore: creds}
}
