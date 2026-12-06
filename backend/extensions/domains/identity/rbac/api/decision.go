package api

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

type Permission interface {
	AllowedPermission(context.Context, access.Principal, string) (bool, error)
	AllowedPermissionDirect(context.Context, access.Principal, string) (bool, error)
}
