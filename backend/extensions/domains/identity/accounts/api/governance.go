package api

import "context"

// GovernancePolicy represents the active runtime account & privilege safety guardrail settings.
type GovernancePolicy struct {
	PreventSelfLockout        bool
	MinActiveSuperAdmins      int
	ProtectSystemRoles        bool
	EnforcePrivilegeHierarchy bool
	AdminTargetActionPolicy   string
	RequireMemorialReason     bool
}

// GovernanceGuard exposes pure-primitive cross-leaf account & privilege safety policy checks
// via accounts.governance-guard@1.0.0 so sibling leaves bind statically without importing accounts/api.
type GovernanceGuard interface {
	CheckTargetAction(ctx context.Context, actorAccountID string, targetUID int64, action string) (violation string, err error)
	CheckRoleAssignment(ctx context.Context, actorAccountID string, targetUID int64, nextRoles []string) (violation string, err error)
	IsProtectedRole(roleName string) bool
}

// RoleQuorumStore extends CredentialStore with active role-holder counting for quorum checks.
type RoleQuorumStore interface {
	CountActiveWithRole(ctx context.Context, role, excludeAccountID string, now int64) (int64, error)
}
