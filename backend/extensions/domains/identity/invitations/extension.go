//go:build !dokidoki_independent_store

package invitations

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
)

type Issuer interface {
	LockIssuer(context.Context, int64, string) (string, int64, func() error, error)
}
type Database = store.Database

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
