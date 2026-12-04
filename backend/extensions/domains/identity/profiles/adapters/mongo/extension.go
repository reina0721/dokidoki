package mongo

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store/mongo"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
)

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *driver.Database) error
}
type SetupSink interface{ AddSetup(Setup) error }
type Indexes = store.Indexes
type Database = store.Source

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "profiles", Order: 20, Suborder: 1, Ensure: store.Ensure(in.Indexes)})
}

func RegisterSeed(database Database) (result api.Registration, err error) {
	return store.Registration{Database: database}, nil
}

func RegisterNames(database Database) (result api.Names, err error) {
	return store.Names{Database: database}, nil
}

type ReadInputs struct {
	Database  Database
	Documents Documents
}

func RegisterRelationshipPrivacy(database Database) (result api.RelationshipPrivacy, err error) {
	return store.RelationshipPrivacy{Database: database}, nil
}

type Documents = store.Documents
type Accounts = identity.Accounts
type Bootstrap = identity.Bootstrap
type Blocking = identity.Blocking
type Following = identity.Following

type ExportInputs struct {
	Setups  SetupSink
	Indexes store.ReadViews
}

func RegisterReadExports(in ExportInputs) error {
	return in.Setups.AddSetup(Setup{ID: "profiles.read-exports", Order: 21, Suborder: 1, Ensure: func(ctx context.Context, db *driver.Database) error { return store.EnsureExports(ctx, db, in.Indexes) }})
}

func RegisterCommunitySetup(in ExportInputs) error {
	return in.Setups.AddSetup(Setup{ID: "profiles.community-v1", Order: 22, Ensure: func(ctx context.Context, db *driver.Database) error {
		return store.EnsureCommunity(ctx, db, in.Indexes)
	}})
}

func BindCommunitySource(db Database) (result api.CommunitySource, err error) {
	return store.SenderFacts{Database: db}, nil
}

func RegisterPublicAuthorSetup(in ExportInputs) error {
	return in.Setups.AddSetup(Setup{ID: "profiles.public-author-v1", Order: 22, Suborder: 1, Ensure: func(ctx context.Context, db *driver.Database) error {
		return store.EnsurePublicAuthor(ctx, db, in.Indexes)
	}})
}

func BindPublicAuthorSource(db Database) (result api.PublicAuthorSource, err error) {
	return store.SenderFacts{Database: db}, nil
}

func RegisterVideoSetup(in ExportInputs) error {
	return in.Setups.AddSetup(Setup{ID: "profiles.video-v1", Order: 22, Suborder: 2, Ensure: func(ctx context.Context, db *driver.Database) error {
		return store.EnsureVideo(ctx, db, in.Indexes)
	}})
}

func BindVideoSource(db Database) (result api.VideoSource, err error) {
	return store.SenderFacts{Database: db}, nil
}

type TagPayloadSetupInputs struct {
	Setups  SetupSink
	Indexes store.LegacyPayload
}

func RegisterVideoTagSetup(in TagPayloadSetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "profiles.video-tag-v1", Order: 22, Suborder: 3, Ensure: func(ctx context.Context, db *driver.Database) error {
		return store.EnsureVideoTagPayload(ctx, db, in.Indexes)
	}})
}
func BindVideoTagPayload(db Database) (result api.VideoTagPayload, err error) {
	return store.SenderFacts{Database: db}, nil
}
