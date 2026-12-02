package rbac

import (
	"context"
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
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
	return BindHTTP(out, p.DB, p.Tx, p.Accounts, p.Grants, p.Profiles, p.Guard, p.Cookies, p.JSON, p.Colors, nil)
}

func BindHTTP(out transport.Routes, db Database, tx transaction.Transactor, accounts RoleSource, grants RoleWriter, profiles Projection, guard Protection, cookies Decimal, json JSON, colors Colors, recorder audit.Recorder) error {
	return BindObservedHTTP(out, db, tx, accounts, grants, profiles, guard, cookies, json, colors, recorder, nil)
}
func BindObservedHTTP(out transport.Routes, db Database, tx transaction.Transactor, accounts RoleSource, grants RoleWriter, profiles Projection, guard Protection, cookies Decimal, json JSON, colors Colors, recorder audit.Recorder, observer telemetry.Observer) error {
	return BindSources(out, db, tx, accounts, grants, profiles, guard, cookies, json, colors, recorder, observer, nil, nil)
}

func BindSources(out transport.Routes, db Database, tx transaction.Transactor, accounts RoleSource, grants RoleWriter, profiles Projection, guard Protection, cookies Decimal, json JSON, colors Colors, recorder audit.Recorder, observer telemetry.Observer, wall clock.Source, bytes io.Reader) error {
	s := &store.RBAC{Observer: observer, DB: db, Tx: tx, Accounts: accounts, Grants: grants, Profiles: profiles}
	h := endpoint.New(s, guard, cookies, json, colors)
	h.Clock = wall
	h.Bytes = bytes
	h.Audit = recorder
	return h.Register(out)
}
