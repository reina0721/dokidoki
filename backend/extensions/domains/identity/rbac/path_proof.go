package rbac

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

type PathProofInputs struct {
	Source interface {
		AllowedPermission(context.Context, access.Principal, string) (bool, error)
	}
	PermissionChecks interface{ AddPermissionCheck(access.PermissionCheck) error }
}

func ContributePath(in PathProofInputs) error {
	return in.PermissionChecks.AddPermissionCheck(in.Source.AllowedPermission)
}
