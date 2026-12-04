package mongo

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/mutation"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/mongo"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/visibility"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
)

type Database interface{ store.Database }
type Profiles interface{ CommunityProfileSourceV1() string }
type Tags interface{ list.TagDocuments }
type Writes interface{ mutation.RuleWrites }
type Rules interface{ visibility.Reader }
type Lists interface{ list.Reader }
type ListInputs struct {
	Database     Database
	Profiles     Profiles
	Tags         Tags
	Transactions transaction.Transactor
	Observer     telemetry.Observer
	Documents    store.Adapters
}

func BindWrites(db Database) (result Writes, err error)           { return &store.Blocks{DB: db}, nil }
func BindRules(db Database) (result Rules, err error)             { return &store.Blocks{DB: db}, nil }
func BindRelations(db Database) (result api.Relations, err error) { return &store.Blocks{DB: db}, nil }
func BindList(in ListInputs) (reader Lists, err error) {
	return &store.Blocks{DB: in.Database, Tx: in.Transactions, Profiles: in.Profiles, Tags: in.Tags, Observer: in.Observer, Adapters: in.Documents}, nil
}

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *driver.Database) error
}
type SetupSink interface{ AddSetup(Setup) error }
type SetupInputs struct {
	Setups  SetupSink
	Indexes store.Indexes
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "block", Order: 40, Ensure: func(ctx context.Context, db *driver.Database) error {
		return store.EnsureBlockIndexes(ctx, db, in.Indexes)
	}})
}
