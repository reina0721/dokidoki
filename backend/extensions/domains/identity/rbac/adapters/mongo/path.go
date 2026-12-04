package mongo

import (
	rbac "github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store/mongo"
)

type PermissionInputs struct {
	Database Database
	Accounts RoleSource
}

func OpenPath(in PermissionInputs) (result rbac.EffectivePaths, err error) {
	return store.Roles{DB: in.Database, Accounts: in.Accounts}, nil
}
