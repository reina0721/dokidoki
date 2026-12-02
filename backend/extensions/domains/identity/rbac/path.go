package rbac

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
)

func RegisterPath(a RoleSource, db Database) (api.Permission, error) {
	return internal.Decision{Roles: store.Roles{Accounts: a, DB: db}}, nil
}
