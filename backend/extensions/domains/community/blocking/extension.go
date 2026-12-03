//go:build !dokidoki_independent_store

package blocking

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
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

type VisibilityInputs struct {
	Database Database
	Accounts Identity
	Observer telemetry.Observer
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
	return BindHTTP(routes, d.DB, d.Tx, d.Accounts, d.Locks, d.Profiles, d.Tags, d.Adapters, d.Patterns, d.Cookies, d.JSON, nil, nil)
}

func BindHTTP(routes transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, locks SessionLock, profiles Profiles, tags Tags, adapters Adapters, patterns Patterns, cookies Cookies, json JSON, observer telemetry.Observer, policy admission.Policy) error {
	s := &store.Blocks{Admission: policy, Observer: observer, DB: db, Tx: tx, Accounts: accounts, Locks: locks, Profiles: profiles, Tags: tags, Adapters: adapters}
	if err := wire.RegisterMutations(routes, mutation.Actions{Store: s, Patterns: patterns}, cookies, json); err != nil {
		return err
	}
	return wire.RegisterList(routes, list.Query{Store: s, Identity: accounts}, cookies, json)
}
