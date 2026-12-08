package invitations

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
)

type Issuer interface {
	LockIssuer(context.Context, int64, string) (string, int64, func() error, error)
}

type RepositoryInputs struct {
	Store  datastore.Store
	Issuer Issuer
}

func BindRepository(in RepositoryInputs) (result api.Repository, err error) {
	return &store.Store{Store: in.Store, Issuer: in.Issuer}, nil
}

func BindClaim(ds datastore.Store) (claims api.Claims, err error) {
	return &store.Store{Store: ds}, nil
}
