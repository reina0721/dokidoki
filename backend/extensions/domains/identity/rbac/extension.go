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
	return BindSources(HTTPInputs{
		Routes: out, Database: p.DB, Transactions: p.Tx, RoleSource: p.Accounts,
		RoleWriter: p.Grants, ProfileProjection: p.Profiles, Decisions: p.Guard, Cookies: p.Cookies,
		JSON: p.JSON, Validator: p.Colors,
	})
}

type HTTPInputs struct {
	Routes            transport.Routes
	Database          Database
	Transactions      transaction.Transactor
	RoleSource        RoleSource
	RoleWriter        RoleWriter
	ProfileProjection Projection
	Decisions         Protection
	Cookies           Decimal
	JSON              JSON
	Validator         Colors
	Audit             audit.Recorder
	Observer          telemetry.Observer
	Clock             clock.Source
	RandomBytes       io.Reader
}

func BindSources(in HTTPInputs) error {
	s := &store.RBAC{Observer: in.Observer, DB: in.Database, Tx: in.Transactions, Accounts: in.RoleSource, Grants: in.RoleWriter, Profiles: in.ProfileProjection}
	h := endpoint.New(s, in.Decisions, in.Cookies, in.JSON, in.Validator)
	h.Clock = in.Clock
	h.Bytes = in.RandomBytes
	h.Audit = in.Audit
	return h.Register(in.Routes)
}
