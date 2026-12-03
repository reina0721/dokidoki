package rbac

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
)

type PathInputs struct {
	RoleSource RoleSource
	Database   Database
}

func BindPath(in PathInputs) (result api.Permission, err error) {
	return internal.Decision{Roles: store.Roles{Accounts: in.RoleSource, DB: in.Database}}, nil
}

func RegisterPath(a RoleSource, db Database) (api.Permission, error) {
	return BindPath(PathInputs{
		RoleSource: a,
		Database:   db,
	})
}
