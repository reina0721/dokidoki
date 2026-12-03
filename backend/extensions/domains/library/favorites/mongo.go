//go:build !dokidoki_independent_store

package favorites

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	usecase "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/folders"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Setup) error }

type Database = store.Database
type Documents = store.Documents
type Accounts = usecase.Accounts
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON
type Indexes = store.Indexes

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "favorites", Order: 100, Ensure: store.EnsureIndex(in.Indexes)})
}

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
