package rbac

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
)

type RoleWriter = store.RoleWriter
type AccountDirectory = store.AccountDirectory

type RepositoryInputs struct {
	Store      datastore.Store
	RoleWriter RoleWriter
	Accounts   AccountDirectory
	Observer   telemetry.Observer
	Cache      store.CacheInvalidator
}

func BindRepository(in RepositoryInputs) (result Repository, err error) {
	return store.Management{RBAC: &store.RBAC{
		Store:    in.Store,
		Grants:   in.RoleWriter,
		Accounts: in.Accounts,
		Observer: in.Observer,
		Cache:    in.Cache,
		AutoSeed: true,
	}}, nil
}
