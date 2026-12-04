package rbac

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type Connection = dbconn.Connection
type RoleWriter = store.RoleWriter

type RepositoryInputs struct {
	Database     Connection
	Transactions transaction.Transactor
	RoleWriter   RoleWriter
	Observer     telemetry.Observer
}

func BindRepository(in RepositoryInputs) (result Repository, err error) {
	return store.Management{RBAC: &store.RBAC{DB: in.Database, Tx: in.Transactions, Grants: in.RoleWriter, Observer: in.Observer}}, nil
}
