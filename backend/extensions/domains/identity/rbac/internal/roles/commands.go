package roles

import (
	"context"
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
)

type Commands interface {
	CreateRole(context.Context, api.RBACRole) (api.RBACRole, error)
	DeleteRole(context.Context, string) error
	SetPermissions(context.Context, string, string, []string, int64) (api.RBACRole, error)
}

type Input struct {
	Name                     string
	Type, Color, Description *string
	Permissions              []string
}

func CreateRole(s Commands, ctx context.Context, actor string, in Input, wall clock.Source, bytes io.Reader) result.Decision {
	if in.Name == "" {
		return result.Decision{Disposition: audit.Denied, Code: result.RoleNameMissing}
	}
	now, version := clock.Now(wall).UnixMilli(), 0
	id, err := entropy.UUIDv4(bytes)
	if err != nil {
		return result.Decision{Disposition: audit.Failed, Cause: err, Code: result.RoleIDUnavailable}
	}
	role := api.RBACRole{UUID: id, Name: in.Name, Type: in.Type, Color: in.Color, Description: in.Description, Permissions: []string{}, Version: &version, Created: now, Edited: now, Creator: actor, Editor: actor}
	created, err := s.CreateRole(ctx, role)
	if err != nil {
		return result.Decision{Disposition: audit.WriteFailure(err), Cause: err, Code: result.RoleWriteFailed}
	}
	return result.Decision{Disposition: audit.Succeeded, Code: result.RoleCreated, Role: &created}
}

func DeleteRole(s Commands, ctx context.Context, _ string, in Input) result.Decision {
	outcome := audit.Unconfirmed
	var err error
	if repository, ok := s.(interface {
		DeleteRoleMatched(context.Context, string) (bool, error)
	}); ok {
		var matched bool
		matched, err = repository.DeleteRoleMatched(ctx, in.Name)
		outcome = audit.Unchanged
		if matched {
			outcome = audit.Succeeded
		}
	} else {
		err = s.DeleteRole(ctx, in.Name)
	}
	if err != nil {
		return result.Decision{Disposition: audit.WriteFailure(err), Cause: err, Code: result.RoleDeleteFailed}
	}
	return result.Decision{Disposition: outcome, Code: result.RoleDeleted}
}

func SetPermissions(s Commands, ctx context.Context, actor string, in Input, wall clock.Source) result.Decision {
	role, err := s.SetPermissions(ctx, in.Name, actor, in.Permissions, clock.Now(wall).UnixMilli())
	if fault.Is(err, api.ErrRBACReference) {
		return result.Decision{Disposition: audit.Denied, Code: result.PermissionPathUnknown}
	}
	if err != nil {
		outcome := audit.WriteFailure(err)
		if fault.Is(err, api.ErrAbsent) {
			outcome = audit.Denied
		}
		return result.Decision{Disposition: outcome, Cause: err, Code: result.PermissionWriteFailed}
	}
	return result.Decision{Disposition: audit.Succeeded, Code: result.PermissionsUpdated, Role: &role}
}
