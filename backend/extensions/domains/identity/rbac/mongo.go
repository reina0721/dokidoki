//go:build !dokidoki_independent_store

package rbac

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Setup) error }
type Indexes = store.Indexes

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "rbac", Order: 10, Ensure: func(ctx context.Context, db *mongo.Database) error {
		return store.EnsureRBACIndexes(ctx, db, in.Indexes)
	}})
}

type RoleSource = store.RoleSource

type Database = store.Database
type RoleWriter = store.RoleWriter
type Projection = store.ProfileProjection
type Ports struct {
	DB       Database
	Tx       transaction.Transactor
	Accounts RoleSource
	Grants   RoleWriter
	Profiles Projection
	Guard    Protection
	Cookies  Decimal
	JSON     JSON
	Colors   Colors
}

func RegisterHTTP(out transport.Routes, p Ports) error {
	s := store.Management{RBAC: &store.RBAC{DB: p.DB, Tx: p.Tx, Accounts: p.Accounts, Grants: p.Grants, Profiles: p.Profiles}}
	return RegisterRoutes(RouteInputs{Routes: out, Repository: s, Decisions: p.Guard, Cookies: p.Cookies, JSON: p.JSON, Validator: p.Colors})
}

type RepositoryInputs struct {
	Database     Database
	Transactions transaction.Transactor
	RoleWriter   RoleWriter
	Observer     telemetry.Observer
}

func BindRepository(in RepositoryInputs) (result Repository, err error) {
	return store.Management{RBAC: &store.RBAC{DB: in.Database, Tx: in.Transactions, Grants: in.RoleWriter, Observer: in.Observer}}, nil
}
