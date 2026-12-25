// Package policy declares the dynamic runtimecfg schema for namespace "accounts"
// and evaluates configurable account lifecycle & privilege safety guardrails
// decoupled from underlying universal account state-machine mechanisms.
package policy

import (
	"context"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

const (
	Namespace = "accounts"

	RoleSuperAdmin = "super_admin"
	RoleAdmin      = "admin"
	RoleUser       = "user"

	AdminTargetRequireRoleUnassign   = "require_role_unassign"
	AdminTargetAllowSuperAdminDirect = "allow_super_admin_direct"

	DefaultPreventSelfLockout        = true
	DefaultMinActiveSuperAdmins      = 1
	DefaultProtectSystemRoles        = true
	DefaultEnforcePrivilegeHierarchy = true
	DefaultAdminTargetActionPolicy   = AdminTargetRequireRoleUnassign
	DefaultRequireMemorialReason     = true

	MinSuperAdminQuorum = 0
	MaxSuperAdminQuorum = 10

	ActionMemorialize        = "memorialize"
	ActionUnmemorialize      = "unmemorialize"
	ActionBan                = "ban"
	ActionMute               = "mute"
	ActionUnrestrict         = "unrestrict"
	ActionProfileClear       = "profile_clear"
	ActionProfileEdit        = "profile_edit"
	ActionCapabilityRestrict = "capability_restrict"
	ActionCreditDeduct       = "credit_deduct"
	ActionPasswordReset      = "password_reset"
	ActionSessionRevoke      = "session_revoke"
	ActionFactorUnbind       = "factor_unbind"
	ActionDeactivationCancel = "deactivation_cancel"

	ViolationSelfActionForbidden       = "self_action_forbidden"
	ViolationLastSuperAdminProtected   = "last_super_admin_protected"
	ViolationPrivilegeHierarchyDenied  = "privilege_hierarchy_denied"
	ViolationAdminRoleUnassignRequired = "admin_role_unassign_required"
	ViolationSystemRoleProtected       = "system_role_protected"
	ViolationMemorialReasonRequired    = "memorial_reason_required"
)

// ViolationError wraps a governance policy violation code returned by domain operations.
type ViolationError struct {
	Code string
}

func (e ViolationError) Error() string {
	return "accounts governance policy violation: " + e.Code
}

// Settings holds effective dynamic safety guardrail parameters for domains.accounts.
// Exported PascalCase field names match camelCase runtimecfg JSON keys automatically.
type Settings struct {
	PreventSelfLockout        bool
	MinActiveSuperAdmins      int
	ProtectSystemRoles        bool
	EnforcePrivilegeHierarchy bool
	AdminTargetActionPolicy   string
	RequireMemorialReason     bool
}

// Defaults returns the secure-by-default runtime safety policy when no override exists.
func Defaults() Settings {
	return Settings{
		PreventSelfLockout:        DefaultPreventSelfLockout,
		MinActiveSuperAdmins:      DefaultMinActiveSuperAdmins,
		ProtectSystemRoles:        DefaultProtectSystemRoles,
		EnforcePrivilegeHierarchy: DefaultEnforcePrivilegeHierarchy,
		AdminTargetActionPolicy:   DefaultAdminTargetActionPolicy,
		RequireMemorialReason:     DefaultRequireMemorialReason,
	}
}

func normalize(s Settings) Settings {
	if s.MinActiveSuperAdmins < MinSuperAdminQuorum {
		s.MinActiveSuperAdmins = MinSuperAdminQuorum
	}
	if s.MinActiveSuperAdmins > MaxSuperAdminQuorum {
		s.MinActiveSuperAdmins = MaxSuperAdminQuorum
	}
	switch strings.ToLower(strings.TrimSpace(s.AdminTargetActionPolicy)) {
	case AdminTargetAllowSuperAdminDirect:
		s.AdminTargetActionPolicy = AdminTargetAllowSuperAdminDirect
	default:
		s.AdminTargetActionPolicy = AdminTargetRequireRoleUnassign
	}
	return s
}

// ToAPIPolicy converts normalized Settings to the domain API projection.
func (s Settings) ToAPIPolicy() api.GovernancePolicy {
	n := normalize(s)
	return api.GovernancePolicy{
		PreventSelfLockout:        n.PreventSelfLockout,
		MinActiveSuperAdmins:      n.MinActiveSuperAdmins,
		ProtectSystemRoles:        n.ProtectSystemRoles,
		EnforcePrivilegeHierarchy: n.EnforcePrivilegeHierarchy,
		AdminTargetActionPolicy:   n.AdminTargetActionPolicy,
		RequireMemorialReason:     n.RequireMemorialReason,
	}
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "accounts".
func SchemaSpec() runtimecfg.SchemaSpec {
	minQuorum := float64(MinSuperAdminQuorum)
	maxQuorum := float64(MaxSuperAdminQuorum)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.accounts",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "preventSelfLockout",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultPreventSelfLockout,
				Group:          "self_protection",
				HotReload:      true,
				DescriptionKey: "accounts.cfg_prevent_self_lockout",
			},
			{
				Key:            "minActiveSuperAdmins",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMinActiveSuperAdmins,
				Min:            &minQuorum,
				Max:            &maxQuorum,
				Group:          "quorum_hierarchy",
				HotReload:      true,
				DescriptionKey: "accounts.cfg_min_active_super_admins",
			},
			{
				Key:            "protectSystemRoles",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultProtectSystemRoles,
				Group:          "quorum_hierarchy",
				HotReload:      true,
				DescriptionKey: "accounts.cfg_protect_system_roles",
			},
			{
				Key:            "enforcePrivilegeHierarchy",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultEnforcePrivilegeHierarchy,
				Group:          "quorum_hierarchy",
				HotReload:      true,
				DescriptionKey: "accounts.cfg_enforce_privilege_hierarchy",
			},
			{
				Key:            "adminTargetActionPolicy",
				Type:           runtimecfg.TypeString,
				Default:        DefaultAdminTargetActionPolicy,
				Enum:           []string{AdminTargetRequireRoleUnassign, AdminTargetAllowSuperAdminDirect},
				Group:          "quorum_hierarchy",
				HotReload:      true,
				DescriptionKey: "accounts.cfg_admin_target_action_policy",
			},
			{
				Key:            "requireMemorialReason",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultRequireMemorialReason,
				Group:          "lifecycle",
				HotReload:      true,
				DescriptionKey: "accounts.cfg_require_memorial_reason",
			},
		},
	}
}

// Guard evaluates account & privilege safety policies over a lock-free runtimecfg.Snapshot.
type Guard struct {
	snap  runtimecfg.Snapshot[Settings]
	store api.CredentialStore
	clock clock.Source
}

// NewGuard creates a policy Guard backed by an O(1) atomic runtimecfg snapshot (or defaults when reader is nil).
func NewGuard(reader runtimecfg.Reader, store api.CredentialStore, clk clock.Source) *Guard {
	return &Guard{
		snap:  runtimecfg.NewSnapshot(reader, Namespace, Defaults()),
		store: store,
		clock: clk,
	}
}

// Current returns the normalized active safety policy snapshot.
func (g *Guard) Current() Settings {
	if g == nil || g.snap == nil {
		return Defaults()
	}
	return normalize(g.snap.Get())
}

// IsProtectedRole reports whether roleName is protected from deletion under active runtime policy.
func (g *Guard) IsProtectedRole(roleName string) bool {
	cfg := g.Current()
	if !cfg.ProtectSystemRoles {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(roleName)) {
	case RoleSuperAdmin, RoleAdmin, RoleUser:
		return true
	default:
		return false
	}
}

// CheckMemorialInput verifies policy constraints on memorialization input fields (such as required reason).
func (g *Guard) CheckMemorialInput(reason string) string {
	if g.Current().RequireMemorialReason && strings.TrimSpace(reason) == "" {
		return ViolationMemorialReasonRequired
	}
	return ""
}

// CheckTargetAction evaluates whether actorAccountID is permitted to execute action on targetUID.
// When targetUID does not exist, it returns ("", nil) so the caller's normal 404 path executes cleanly.
func (g *Guard) CheckTargetAction(ctx context.Context, actorAccountID string, targetUID int64, action string) (string, error) {
	if g == nil || g.store == nil || targetUID <= 0 {
		return "", nil
	}
	idLookup, ok := g.store.(api.IdentifierLookup)
	if !ok {
		return "", nil
	}
	target, err := idLookup.ByUID(ctx, targetUID)
	if api.IsMissing(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	cfg := g.Current()
	actorID := strings.TrimSpace(actorAccountID)
	act := strings.ToLower(strings.TrimSpace(action))

	isSelfDisablingOrPunitive := act == ActionMemorialize ||
		act == ActionBan ||
		act == ActionMute ||
		act == ActionProfileClear ||
		act == ActionCapabilityRestrict ||
		act == ActionCreditDeduct ||
		act == ActionPasswordReset ||
		act == ActionSessionRevoke ||
		act == ActionFactorUnbind

	if cfg.PreventSelfLockout && isSelfDisablingOrPunitive && actorID != "" && actorID == target.UUID {
		return ViolationSelfActionForbidden, nil
	}

	targetIsSuper := hasRole(target.Roles, RoleSuperAdmin)
	targetHasAdmin := hasAdminRole(target.Roles)

	if cfg.EnforcePrivilegeHierarchy && (targetIsSuper || (isSelfDisablingOrPunitive && targetHasAdmin && cfg.AdminTargetActionPolicy == AdminTargetAllowSuperAdminDirect)) {
		actorIsSuper, lookupErr := g.isActorSuperAdmin(ctx, actorID, target)
		if lookupErr != nil {
			return "", lookupErr
		}
		if !actorIsSuper {
			return ViolationPrivilegeHierarchyDenied, nil
		}
	}

	if (act == ActionMemorialize || act == ActionBan) && cfg.MinActiveSuperAdmins > 0 && targetIsSuper {
		if violate, qErr := g.wouldBreachSuperAdminQuorum(ctx, target.UUID, cfg.MinActiveSuperAdmins); qErr != nil {
			return "", qErr
		} else if violate {
			return ViolationLastSuperAdminProtected, nil
		}
	}

	if isSelfDisablingOrPunitive && targetHasAdmin && cfg.AdminTargetActionPolicy == AdminTargetRequireRoleUnassign {
		return ViolationAdminRoleUnassignRequired, nil
	}

	return "", nil
}

// CheckRoleAssignment evaluates safety guardrails before replacing targetUID's RBAC roles with nextRoles.
func (g *Guard) CheckRoleAssignment(ctx context.Context, actorAccountID string, targetUID int64, nextRoles []string) (string, error) {
	if g == nil || g.store == nil || targetUID <= 0 {
		return "", nil
	}
	idLookup, ok := g.store.(api.IdentifierLookup)
	if !ok {
		return "", nil
	}
	target, err := idLookup.ByUID(ctx, targetUID)
	if api.IsMissing(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	cfg := g.Current()
	actorID := strings.TrimSpace(actorAccountID)
	hadSuper := hasRole(target.Roles, RoleSuperAdmin)
	willHaveSuper := hasRole(nextRoles, RoleSuperAdmin)

	if cfg.PreventSelfLockout && actorID != "" && actorID == target.UUID && removedAdminRole(target.Roles, nextRoles) {
		return ViolationSelfActionForbidden, nil
	}

	if cfg.EnforcePrivilegeHierarchy && (hadSuper || willHaveSuper) {
		actorIsSuper, lookupErr := g.isActorSuperAdmin(ctx, actorID, target)
		if lookupErr != nil {
			return "", lookupErr
		}
		if !actorIsSuper {
			return ViolationPrivilegeHierarchyDenied, nil
		}
	}

	if hadSuper && !willHaveSuper && cfg.MinActiveSuperAdmins > 0 {
		if violate, qErr := g.wouldBreachSuperAdminQuorum(ctx, target.UUID, cfg.MinActiveSuperAdmins); qErr != nil {
			return "", qErr
		} else if violate {
			return ViolationLastSuperAdminProtected, nil
		}
	}

	return "", nil
}

// CheckNewAccountRoles verifies privilege hierarchy when provisioning a brand-new account with initial roles.
func (g *Guard) CheckNewAccountRoles(ctx context.Context, actorAccountID string, roles []string) (string, error) {
	if g == nil || g.store == nil {
		return "", nil
	}
	cfg := g.Current()
	if !cfg.EnforcePrivilegeHierarchy {
		return "", nil
	}
	if !hasRole(roles, RoleSuperAdmin) {
		return "", nil
	}
	actorID := strings.TrimSpace(actorAccountID)
	actorIsSuper, err := g.isActorSuperAdmin(ctx, actorID, api.Credentials{})
	if err != nil {
		return "", err
	}
	if !actorIsSuper {
		return ViolationPrivilegeHierarchyDenied, nil
	}
	return "", nil
}

// CheckSelfDeactivation ensures self-service account deactivation does not wipe out the last active super_admin.
func (g *Guard) CheckSelfDeactivation(ctx context.Context, accountID string) (string, error) {
	if g == nil || g.store == nil || strings.TrimSpace(accountID) == "" {
		return "", nil
	}
	cfg := g.Current()
	if cfg.MinActiveSuperAdmins <= 0 {
		return "", nil
	}
	target, err := g.store.ByAccountID(ctx, strings.TrimSpace(accountID))
	if api.IsMissing(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !hasRole(target.Roles, RoleSuperAdmin) {
		return "", nil
	}
	violate, err := g.wouldBreachSuperAdminQuorum(ctx, target.UUID, cfg.MinActiveSuperAdmins)
	if err != nil {
		return "", err
	}
	if violate {
		return ViolationLastSuperAdminProtected, nil
	}
	return "", nil
}

func (g *Guard) isActorSuperAdmin(ctx context.Context, actorID string, target api.Credentials) (bool, error) {
	if actorID == "" {
		return false, nil
	}
	if actorID == target.UUID {
		return hasRole(target.Roles, RoleSuperAdmin), nil
	}
	actor, err := g.store.ByAccountID(ctx, actorID)
	if api.IsMissing(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return hasRole(actor.Roles, RoleSuperAdmin), nil
}

func (g *Guard) wouldBreachSuperAdminQuorum(ctx context.Context, excludeAccountID string, minQuorum int) (bool, error) {
	qs, ok := g.store.(api.RoleQuorumStore)
	if !ok {
		return false, nil
	}
	now := clock.Now(g.clock).UnixMilli()
	remaining, err := qs.CountActiveWithRole(ctx, RoleSuperAdmin, excludeAccountID, now)
	if err != nil {
		return false, err
	}
	return remaining < int64(minQuorum), nil
}

func hasRole(roles []string, target string) bool {
	for _, r := range roles {
		if strings.EqualFold(strings.TrimSpace(r), target) {
			return true
		}
	}
	return false
}

func hasAdminRole(roles []string) bool {
	for _, r := range roles {
		norm := strings.ToLower(strings.TrimSpace(r))
		if norm != "" && norm != RoleUser {
			return true
		}
	}
	return false
}

func removedAdminRole(oldRoles, newRoles []string) bool {
	for _, r := range oldRoles {
		norm := strings.ToLower(strings.TrimSpace(r))
		if norm == "" || norm == RoleUser {
			continue
		}
		if !slices.ContainsFunc(newRoles, func(candidate string) bool {
			return strings.EqualFold(strings.TrimSpace(candidate), norm)
		}) {
			return true
		}
	}
	return false
}
