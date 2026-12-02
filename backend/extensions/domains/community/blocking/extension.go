package blocking

import (
	"context"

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
	return store.Visibility{DB: db, Accounts: accounts}, nil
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
	s := &store.Blocks{DB: d.DB, Tx: d.Tx, Accounts: d.Accounts, Locks: d.Locks, Profiles: d.Profiles, Tags: d.Tags, Adapters: d.Adapters}
	if err := wire.RegisterMutations(routes, mutation.Actions{Store: s, Patterns: d.Patterns}, d.Cookies, d.JSON); err != nil {
		return err
	}
	return wire.RegisterList(routes, list.Query{Store: s, Identity: d.Accounts}, d.Cookies, d.JSON)
}
