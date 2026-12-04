// Package mongo binds only the Mongo read and write models owned by groups.
package mongo

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/records"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store/mongo"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Database interface{ store.Database }
type Setup = struct {
	ID              string
	Order, Suborder int
	Ensure          func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Setup) error }

type Indexes interface {
	EnsureReadIndex(context.Context, *mongo.Collection, ...string) error
}
type SetupInputs struct {
	Sink    SetupSink
	Indexes Indexes
}

func RegisterSetup(in SetupInputs) error {
	return in.Sink.AddSetup(Setup{ID: "feedgroups", Order: 41, Ensure: func(ctx context.Context, db *mongo.Database) error {
		groups := db.Collection("feed-groups")
		if err := in.Indexes.EnsureReadIndex(ctx, groups, "feedGroupCreatorUuid"); err != nil {
			return err
		}
		return in.Indexes.EnsureReadIndex(ctx, groups, "feedGroupUuid")
	}})
}
func BindAuthors(db Database) (result api.Authors, err error) {
	return store.Authors{Groups: &store.FeedGroups{Database: db}}, nil
}
func BindAssetInspection(db Database) (reader media.Reader, err error) {
	return store.AssetReader{Database: db}, nil
}

type StoreInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Boundary     store.Joined
}
type Records interface{ records.Store }

func BindRecords(in StoreInputs) (result Records, err error) {
	return &store.FeedGroups{Database: in.Database, Tx: in.Transactions, Boundary: in.Boundary}, nil
}
