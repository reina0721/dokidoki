package favorites

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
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
type Sequence = store.Sequence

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

type HTTPInputs struct {
	Routes       transport.Routes
	Database     Database
	Documents    Documents
	Transactions transaction.Transactor
	Accounts     Accounts
	Cookies      Cookies
	JSON         JSON
	Admission    admission.Policy
	Sequence     Sequence
	Clock        clock.Source
}

func BindSourcesHTTP(in HTTPInputs) error {
	s := usecase.Service{Clock: in.Clock, Policy: in.Admission, Store: store.Store{Sequence: store.SequenceFor(in.Sequence), Database: in.Database, Docs: in.Documents, Tx: in.Transactions}, Accounts: in.Accounts}
	return (httpapi.Handlers{Service: s, Cookies: in.Cookies, JSON: in.JSON}).Register(in.Routes)
}

// These registration signatures are used by applications built before clock and entropy injection.
func RegisterHTTP(out transport.Routes, database Database, docs Documents, tx transaction.Transactor, accounts Accounts, cookies Cookies, codec JSON) error {
	return BindPolicyHTTP(out, database, docs, tx, accounts, cookies, codec, nil)
}

func BindPolicyHTTP(out transport.Routes, database Database, docs Documents, tx transaction.Transactor, accounts Accounts, cookies Cookies, codec JSON, policy admission.Policy) error {
	return BindSourcesHTTP(HTTPInputs{
		Routes:       out,
		Database:     database,
		Documents:    docs,
		Transactions: tx,
		Accounts:     accounts,
		Cookies:      cookies,
		JSON:         codec,
		Admission:    policy,
	})
}
