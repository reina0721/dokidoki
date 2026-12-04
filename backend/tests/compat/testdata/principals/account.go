// Package principals binds the real account provider to an isolated test database.
package principals

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	accounts "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

type Backend interface {
	Connection() accounts.Connection
	transaction.Transactor
}

type Access struct {
	api.Subjects
	api.SessionLock
	api.Roles
	api.Factors
	api.CredentialStore
}

func New(t *testing.T, base Backend) Access {
	t.Helper()
	sub, err := accounts.BindSubject(base.Connection())
	if err != nil {
		t.Fatal(err)
	}
	ports, err := accounts.BindStore(accounts.StoreInputs{Database: base.Connection(), Transactions: base})
	if err != nil {
		t.Fatal(err)
	}
	return Access{Subjects: sub, SessionLock: ports.SessionLock, Roles: ports.Roles, Factors: ports.Factors, CredentialStore: ports.Credentials}
}
