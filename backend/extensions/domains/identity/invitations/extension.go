//go:build !dokidoki_independent_store

package invitations

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Issuer interface {
	LockIssuer(context.Context, int64, string) (string, int64, func() error, error)
}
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

type RepositoryInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Issuer       Issuer
}

func BindRepository(in RepositoryInputs) (result api.Repository, err error) {
	return &store.Store{Database: in.Database, Tx: in.Transactions, Issuer: in.Issuer}, nil
}

func BindClaim(db Database) (claims api.Claims, err error) {
	return &store.Store{Database: db}, nil
}
