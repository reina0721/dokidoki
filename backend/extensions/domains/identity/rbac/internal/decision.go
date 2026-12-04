package internal

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

type Lookup interface {
	LookupPermission(context.Context, access.Principal, string) (bool, error)
}

type Decision struct{ Roles Lookup }

func (d Decision) AllowedPermission(ctx context.Context, principal access.Principal, permission string) (bool, error) {
	if d.Roles == nil || permission == "" || principal.AccountID == "" {
		return false, nil
	}
	return d.Roles.LookupPermission(ctx, principal, permission)
}
