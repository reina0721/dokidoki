// Package principals binds the real account provider to an isolated test database.
package principals

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	accounts "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"testing"
)

type Backend interface {
	accounts.Database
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
	sub, err := accounts.BindSubject(base)
	if err != nil {
		t.Fatal(err)
	}
	store, err := accounts.BindStore(accounts.StoreInputs{Database: base, Transactions: base})
	if err != nil {
		t.Fatal(err)
	}
	return Access{Subjects: sub, SessionLock: store.SessionLock, Roles: store.Roles, Factors: store.Factors, CredentialStore: store.Credentials}
}
