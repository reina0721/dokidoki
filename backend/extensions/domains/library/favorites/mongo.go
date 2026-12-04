//go:build !dokidoki_independent_store

package favorites

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	usecase "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/folders"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store"
)

type Database = store.Database
type Documents = store.Documents
type Accounts = usecase.Accounts
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON

// These registration signatures are used by applications built before clock and entropy injection.
func RegisterHTTP(out transport.Routes, database Database, docs Documents, tx transaction.Transactor, accounts Accounts, cookies Cookies, codec JSON) error {
	return BindPolicyHTTP(out, database, docs, tx, accounts, cookies, codec, nil)
}

func BindPolicyHTTP(out transport.Routes, database Database, docs Documents, tx transaction.Transactor, accounts Accounts, cookies Cookies, codec JSON, policy admission.Policy) error {
	return RegisterStoreHTTP(RouteInputs{
		Routes: out, Store: store.Store{Database: database, Docs: docs, Tx: tx}, Accounts: accounts, Cookies: cookies, JSON: codec, Admission: policy,
	})
}

func BindRepository(in StoreInputs) (result Repository, err error) {
	return store.Store{Database: in.Database, Docs: in.Documents, Tx: in.Transactions}, nil
}

type StoreInputs struct {
	Database     Database
	Documents    Documents
	Transactions transaction.Transactor
}
