package rbac

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
)

type PermissionInputs struct {
	Store    datastore.Store
	Accounts store.AccountDirectory
	Cache    hotcache.Factory
}

func OpenPath(in PermissionInputs) (result EffectivePaths, err error) {
	return store.NewRoles(in.Store, in.Accounts, in.Cache)
}
