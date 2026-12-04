package rbac

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
)

type PermissionInputs struct {
	Database Connection
	Accounts store.AccountDirectory
}

func OpenPath(in PermissionInputs) (result EffectivePaths, err error) {
	return store.Roles{DB: in.Database, Accounts: in.Accounts}, nil
}
