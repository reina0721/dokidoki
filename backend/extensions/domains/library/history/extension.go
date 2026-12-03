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
	return BindWatch(WatchInputs{Database: database, Documents: docs, StableKeys: nil})
}

type WatchInputs struct {
	Database   Database
	Documents  CollectionSource
	StableKeys StableKeys
}

func BindWatch(in WatchInputs) (result api.Recorder, bindErr error) {
	return store.Writer{Database: in.Database, Docs: in.Documents, Keys: in.StableKeys}, nil
}

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "history", Order: 80, Ensure: store.EnsureLookup(in.Indexes)})
}

type HTTPInputs struct {
	Routes     transport.Routes
	Database   Database
	Documents  Documents
	Accounts   Accounts
	Profiles   Profiles
	Videos     Videos
	Validation Validator
	Cookies    Cookies
	JSON       JSON
	Observer   telemetry.Observer
	Admission  admission.Policy
	StableKeys StableKeys
	Clock      clock.Source
}

func BindSourcesHTTP(in HTTPInputs) error {
	s := usecase.Service{Clock: in.Clock, Policy: in.Admission, Accounts: in.Accounts, Validation: in.Validation, Merges: store.Writer{Keys: in.StableKeys, Database: in.Database, Docs: in.Documents}, Filter: store.Filter{Observer: in.Observer, Database: in.Database, Docs: in.Documents, Profiles: in.Profiles, Videos: in.Videos}}
	return (httpapi.Handlers{Service: s, Cookies: in.Cookies, JSON: in.JSON}).Register(in.Routes)
}

// These registration signatures are used by applications built before clock and entropy injection.
func RegisterHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON) error {
	return BindHTTP(out, database, docs, accounts, profiles, videos, validator, cookies, codec, nil)
}

func BindHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON, observer telemetry.Observer) error {
	return BindPolicyHTTP(out, database, docs, accounts, profiles, videos, validator, cookies, codec, observer, nil)
}

func BindPolicyHTTP(out transport.Routes, database Database, docs Documents, accounts Accounts, profiles Profiles, videos Videos, validator Validator, cookies Cookies, codec JSON, observer telemetry.Observer, policy admission.Policy) error {
	return BindSourcesHTTP(HTTPInputs{
		Routes:     out,
		Database:   database,
		Documents:  docs,
		Accounts:   accounts,
		Profiles:   profiles,
		Videos:     videos,
		Validation: validator,
		Cookies:    cookies,
		JSON:       codec,
		Observer:   observer,
		Admission:  policy,
	})
}
