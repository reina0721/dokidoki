package rbac

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"

	endpoint "github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/http"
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

func RegisterSetup(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Setup{ID: "rbac", Order: 10, Ensure: func(ctx context.Context, db *mongo.Database) error { return store.EnsureRBACIndexes(ctx, db, indexes) }})
}

type RoleSource = store.RoleSource

type Database = store.Database
type RoleWriter = store.RoleWriter
type Projection = store.ProfileProjection
type Protection = endpoint.Guard
type Decimal = endpoint.Decimal
type JSON = endpoint.JSON
type Colors = endpoint.Colors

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
	s := &store.RBAC{DB: p.DB, Tx: p.Tx, Accounts: p.Accounts, Grants: p.Grants, Profiles: p.Profiles}
	return endpoint.New(s, p.Guard, p.Cookies, p.JSON, p.Colors).Register(out)
}
