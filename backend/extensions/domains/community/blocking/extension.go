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
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/visibility"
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

func RegisterSetup(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Setup{ID: "block", Order: 40, Ensure: func(ctx context.Context, db *mongo.Database) error { return store.EnsureBlockIndexes(ctx, db, indexes) }})
}
func RegisterVisibility(db Database, accounts Identity) (api.Visibility, error) {
	return BindVisibility(db, accounts, nil)
}
func BindVisibility(db Database, accounts Identity, observer telemetry.Observer) (api.Visibility, error) {
	return store.Visibility{DB: db, Accounts: accounts, Observer: observer}, nil
}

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
	return registerHTTP(routes, d, nil, nil, nil)
}
func BindHTTP(routes transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, locks SessionLock, profiles Profiles, tags Tags, adapters Adapters, patterns Patterns, cookies Cookies, json JSON, observer telemetry.Observer, policy admission.Policy) error {
	return BindTimedHTTP(routes, db, tx, accounts, locks, profiles, tags, adapters, patterns, cookies, json, observer, policy, nil)
}

func BindTimedHTTP(routes transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, locks SessionLock, profiles Profiles, tags Tags, adapters Adapters, patterns Patterns, cookies Cookies, json JSON, observer telemetry.Observer, policy admission.Policy, source clock.Source) error {
	return registerHTTP(routes, Dependencies{DB: db, Tx: tx, Accounts: accounts, Locks: locks, Profiles: profiles, Tags: tags, Adapters: adapters, Patterns: patterns, Cookies: cookies, JSON: json}, observer, policy, source)
}
func registerHTTP(routes transport.Routes, d Dependencies, observer telemetry.Observer, policy admission.Policy, source clock.Source) error {
	s := &store.Blocks{Clock: source, Admission: policy, Observer: observer, DB: d.DB, Tx: d.Tx, Accounts: d.Accounts, Locks: d.Locks, Profiles: d.Profiles, Tags: d.Tags, Adapters: d.Adapters}
	if err := wire.RegisterMutations(routes, mutation.Actions{Store: s, Patterns: d.Patterns}, d.Cookies, d.JSON); err != nil {
		return err
	}
	return wire.RegisterList(routes, list.Query{Store: s, Identity: d.Accounts}, d.Cookies, d.JSON)
}
