//go:build !dokidoki_independent_store

package blocking

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/mutation"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/visibility"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Database = store.Database
type Accounts interface {
	visibility.AccountReader
	store.Targets
}
type Identity = visibility.AccountReader
type Indexes = store.Indexes
type SessionLock = store.Locks
type Profiles = store.Profiles
type Tags = store.Tags
type Adapters = store.Adapters
type Patterns = rules.Pattern
type Cookies = wire.Cookies
type JSON = wire.JSON
type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Setup) error }

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetup(in SetupInputs) error {
	indexes := in.Indexes

	return in.Setups.AddSetup(Setup{ID: "block", Order: 40, Ensure: func(ctx context.Context, db *mongo.Database) error { return store.EnsureBlockIndexes(ctx, db, indexes) }})
}
func RegisterVisibility(db Database, accounts Identity) (api.Visibility, error) {
	return BindVisibility(VisibilityInputs{Database: db, Accounts: accounts, Observer: nil})
}

type VisibilityInputs struct {
	Database Database
	Accounts Identity
	Observer telemetry.Observer
}

func BindVisibility(in VisibilityInputs) (result api.Visibility, bindErr error) {
	return store.Visibility{DB: in.Database, Accounts: in.Accounts, Observer: in.Observer}, nil
}

type HTTPInputs struct {
	Routes       transport.Routes
	Database     Database
	Transactions transaction.Transactor
	Accounts     Accounts
	SessionLock  SessionLock
	Profiles     Profiles
	Tags         Tags
	Documents    Adapters
	Patterns     Patterns
	Cookies      Cookies
	JSON         JSON
	Observer     telemetry.Observer
	Admission    admission.Policy
	Clock        clock.Source
}

func BindTimedHTTP(in HTTPInputs) error {
	s := &store.Blocks{Clock: in.Clock, Admission: in.Admission, Observer: in.Observer, DB: in.Database, Tx: in.Transactions, Accounts: in.Accounts, Locks: in.SessionLock, Profiles: in.Profiles, Tags: in.Tags, Adapters: in.Documents}
	if err := wire.RegisterMutations(in.Routes, mutation.Actions{Store: s, Patterns: in.Patterns}, in.Cookies, in.JSON); err != nil {
		return err
	}
	return wire.RegisterList(in.Routes, list.Query{Store: s, Identity: in.Accounts}, in.Cookies, in.JSON)
}

// These registration signatures are used by applications built before clock and entropy injection.
type Dependencies struct {
	DB       Database
	Tx       transaction.Transactor
	Accounts Accounts
	Locks    SessionLock
	Profiles Profiles
	Tags     Tags
	Adapters Adapters
	Patterns Patterns
	Cookies  Cookies
	JSON     JSON
}

func RegisterHTTP(routes transport.Routes, d Dependencies) error {
	return BindTimedHTTP(HTTPInputs{
		Routes:       routes,
		Database:     d.DB,
		Transactions: d.Tx,
		Accounts:     d.Accounts,
		SessionLock:  d.Locks,
		Profiles:     d.Profiles,
		Tags:         d.Tags,
		Documents:    d.Adapters,
		Patterns:     d.Patterns,
		Cookies:      d.Cookies,
		JSON:         d.JSON,
	})
}

func BindHTTP(routes transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, locks SessionLock, profiles Profiles, tags Tags, adapters Adapters, patterns Patterns, cookies Cookies, json JSON, observer telemetry.Observer, policy admission.Policy) error {
	return BindTimedHTTP(HTTPInputs{
		Routes:       routes,
		Database:     db,
		Transactions: tx,
		Accounts:     accounts,
		SessionLock:  locks,
		Profiles:     profiles,
		Tags:         tags,
		Documents:    adapters,
		Patterns:     patterns,
		Cookies:      cookies,
		JSON:         json,
		Observer:     observer,
		Admission:    policy,
	})
}
