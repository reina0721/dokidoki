//go:build !dokidoki_independent_store

package history

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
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

type Database = store.Database
type Documents = store.Documents
type CollectionSource = store.CollectionSource
type Indexes = store.Indexes
type Profiles = store.Profiles
type Videos = store.Videos

func RegisterWatch(database Database, docs CollectionSource) (api.Recorder, error) {
	return store.Writer{Database: database, Docs: docs}, nil
}

type WatchInputs struct {
	Database  Database
	Documents CollectionSource
}

type Writers struct {
	Watch  api.Recorder
	Merges Merges
}

func BindWatch(in WatchInputs) (result Writers, err error) {
	w := store.Writer{Database: in.Database, Docs: in.Documents}
	return Writers{Watch: w, Merges: w}, nil
}

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "history", Order: 80, Ensure: store.EnsureLookup(in.Indexes)})
}

type FilterSources struct {
	Database  store.Database
	Documents store.Documents
	Observer  telemetry.Observer
}

func BindFilter(in FilterSources) (query Filtering, err error) {
	return store.Filter{Database: in.Database, Docs: in.Documents, Observer: in.Observer}, nil
}

// These registration signatures are used by applications built before clock and entropy injection.
func RegisterHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON) error {
	return BindHTTP(out, database, docs, accounts, profiles, videos, validator, cookies, codec, nil)
}

func BindHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON, observer telemetry.Observer) error {
	return BindPolicyHTTP(out, database, docs, accounts, profiles, videos, validator, cookies, codec, observer, nil)
}

func BindPolicyHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON, observer telemetry.Observer, policy admission.Policy) error {
	s := usecase.Service{Accounts: accounts, Validation: validator, Policy: policy, Merges: store.Writer{Database: database, Docs: docs}, Filter: store.Filter{Database: database, Docs: docs, Observer: observer, Profiles: profiles, Videos: videos}}
	return (httpapi.Handlers{Service: s, Cookies: cookies, JSON: codec}).Register(out)
}
