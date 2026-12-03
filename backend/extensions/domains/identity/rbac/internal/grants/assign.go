package grants

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
)

type Commands interface {
	SetUserRoles(context.Context, api.Subject, []string, int64) error
	UserRoles(context.Context, int64) (api.RBACUserRoles, error)
}

type Input struct {
	UUID  string
	UID   *int64
	Roles []string
}

func SetUserRoles(s Commands, ctx context.Context, actor string, in Input, wall clock.Source) result.Decision {
	if in.UUID == "" && (in.UID == nil || *in.UID == 0) {
		return result.Decision{Disposition: audit.Denied, Code: result.SubjectMissing}
	}
	err := s.SetUserRoles(ctx, api.Subject{UUID: in.UUID, UID: in.UID}, in.Roles, clock.Now(wall).UnixMilli())
	if fault.Is(err, api.ErrRBACReference) {
		return result.Decision{Disposition: audit.Denied, Code: result.GrantRoleUnknown}
	}
	if err != nil {
		outcome := audit.WriteFailure(err)
		if fault.Is(err, api.ErrAbsent) {
			outcome = audit.Denied
		}
		return result.Decision{Disposition: outcome, Cause: err, Code: result.GrantWriteFailed}
	}
	return result.Decision{Disposition: audit.Succeeded, Code: result.GrantsUpdated}
}

func UserRoles(s Commands, ctx context.Context, uid int64, valid bool) result.Decision {
	if !valid {
		return result.Decision{Code: result.InvalidLookupUID}
	}
	user, err := s.UserRoles(ctx, uid)
	if err != nil {
		return result.Decision{Code: result.UserLookupFailed, Cause: err}
	}
	return result.Decision{Code: result.UserRead, User: &user}
}
