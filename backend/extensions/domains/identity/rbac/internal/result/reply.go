package result

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

type Code uint8

const (
	Unknown Code = iota
	RoleNameMissing
	RoleWriteFailed
	RoleCreated
	RoleDeleteFailed
	RoleDeleted
	PermissionPathUnknown
	PermissionWriteFailed
	PermissionsUpdated
	PathMissing
	PathWriteFailed
	PathCreated
	PathAssigned
	PathDeleteFailed
	PathDeleted
	SubjectMissing
	GrantRoleUnknown
	GrantWriteFailed
	GrantsUpdated
	UserLookupFailed
	UserRead
	RoleIDUnavailable
	PathIDUnavailable
	InvalidLookupUID
)

type Decision struct {
	Code        Code
	Disposition audit.Outcome
	Cause       error
	Role        *api.RBACRole
	Path        *api.RBACPath
	User        *api.RBACUserRoles
}
