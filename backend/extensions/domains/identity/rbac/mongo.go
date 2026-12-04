//go:build !dokidoki_independent_store

package rbac

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
)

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
