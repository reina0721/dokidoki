package mongo

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Database = store.Database
type Preparation = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Preparation) error }
type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(Preparation{ID: "invitations", Order: 20, Suborder: 2, Ensure: func(ctx context.Context, db *mongo.Database) error {
		return in.Indexes.EnsureUniqueFields(ctx, db.Collection("user-invitation-codes"), "invitationCode")
	}})
}

type Outputs struct {
	Records api.Records
	Links   api.ProfileLinks
}

func BindRecords(db Database) (out Outputs, err error) {
	if db == nil {
		return out, errors.New("missing invitation database")
	}
	s := &store.Store{Database: db}
	return Outputs{Records: s, Links: s}, nil
}

type ReadViews interface {
	EnsureReadProjection(context.Context, *mongo.Database, string, string, ...string) error
}
type ExportInputs struct {
	Setups SetupSink
	Views  ReadViews
}

func RegisterExports(in ExportInputs) error {
	return in.Setups.AddSetup(Preparation{ID: "invitations-profile-links", Order: 21, Suborder: 2, Ensure: func(ctx context.Context, db *mongo.Database) error {
		return in.Views.EnsureReadProjection(ctx, db, store.ProfileSource, "user-invitation-codes", "assigneeUUID", "invitationCode")
	}})
}
