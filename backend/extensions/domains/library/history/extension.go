package history

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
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
type StableKeys = store.StableKeys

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
	return BindWatch(database, docs, nil)
}
func BindWatch(database Database, docs CollectionSource, keys StableKeys) (api.Recorder, error) {
	return store.Writer{Database: database, Docs: docs, Keys: keys}, nil
}
func RegisterSetups(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Setup{ID: "history", Order: 80, Ensure: store.EnsureLookup(indexes)})
}
func RegisterHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON) error {
	return BindHTTP(out, database, docs, accounts, profiles, videos, validator, cookies, codec, nil)
}
func BindHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON, observer telemetry.Observer) error {
	return BindPolicyHTTP(out, database, docs, accounts, profiles, videos, validator, cookies, codec, observer, nil)
}

func BindPolicyHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON, observer telemetry.Observer, policy admission.Policy) error {
	return BindSourcesHTTP(out, database, docs, accounts, profiles, videos, validator, cookies, codec, observer, policy, nil, nil)
}

func BindSourcesHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON, observer telemetry.Observer, policy admission.Policy, keys StableKeys, source clock.Source) error {
	s := usecase.Service{Clock: source, Policy: policy, Accounts: accounts, Validation: validator, Merges: store.Writer{Keys: keys, Database: database, Docs: docs}, Filter: store.Filter{Observer: observer, Database: database, Docs: docs, Profiles: profiles, Videos: videos}}
	return (httpapi.Handlers{Service: s, Cookies: cookies, JSON: codec}).Register(out)
}
