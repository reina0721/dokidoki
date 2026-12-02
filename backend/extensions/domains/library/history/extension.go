package history

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	usecase "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/history"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/store"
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
type CollectionSource = store.CollectionSource
type Accounts = usecase.Accounts
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON
type Indexes = store.Indexes
type Profiles = store.Profiles
type Videos = store.Videos
type Validator = usecase.Validator

func RegisterWatch(database Database, docs CollectionSource) (api.Recorder, error) {
	return store.Writer{Database: database, Docs: docs}, nil
}
func RegisterSetups(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Setup{ID: "history", Order: 80, Ensure: store.EnsureLookup(indexes)})
}
func RegisterHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON) error {
	s := usecase.Service{Accounts: accounts, Validation: validator, Merges: store.Writer{Database: database, Docs: docs}, Filter: store.Filter{Database: database, Docs: docs, Profiles: profiles, Videos: videos}}
	return (httpapi.Handlers{Service: s, Cookies: cookies, JSON: codec}).Register(out)
}
