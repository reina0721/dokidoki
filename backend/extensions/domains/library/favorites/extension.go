package favorites

import (
	"context"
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

func RegisterSetups(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Setup{ID: "favorites", Order: 100, Ensure: store.EnsureIndex(indexes)})
}
func RegisterHTTP(out transport.Routes, database Database, docs Documents, tx transaction.Transactor, accounts Accounts, cookies Cookies, codec JSON) error {
	s := usecase.Service{Store: store.Store{Database: database, Docs: docs, Tx: tx}, Accounts: accounts}
	return (httpapi.Handlers{Service: s, Cookies: cookies, JSON: codec}).Register(out)
}
