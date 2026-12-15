// Package accountops provides the offline host-only break-glass inspection and recovery unit
// for domains.accounts, operating directly on universal store state transitions with durable audit logging.
package accountops

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/policy"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	ActionKey          = "ACCOUNTS_OPS_ACTION"
	UIDKey             = "ACCOUNTS_OPS_UID"
	EmailKey           = "ACCOUNTS_OPS_EMAIL"
	GrantSuperAdminKey = "ACCOUNTS_OPS_GRANT_SUPER_ADMIN"
	NewPasswordKey     = "ACCOUNTS_OPS_NEW_PASSWORD"
	Reset2FAKey        = "ACCOUNTS_OPS_RESET_2FA"
	NoteKey            = "ACCOUNTS_OPS_NOTE"

	ActionInspect = "inspect"
	ActionRecover = "recover"

	actorBreakGlass = "break-glass:account-ops"
)

// Settings holds validated environment configuration for domains.accounts.ops.
type Settings struct {
	Disabled        bool
	Action          string
	UID             int64
	Email           string
	GrantSuperAdmin bool
	NewPassword     string
	Reset2FA        bool
	Note            string
}

// PATRevoker structurally matches the revocation method of pats.store@1.0.0.
type PATRevoker interface {
	RevokeAllForAccount(ctx context.Context, accountID string, now int64) error
}

// Load parses and validates break-glass account operation configuration from config.Section.
func Load(ctx context.Context, s config.Section) (Settings, error) {
	cfg := Settings{Action: ActionInspect}
	if s == nil {
		return cfg, ctx.Err()
	}
	if target, ok := s.Lookup("OPS_TARGET"); ok && strings.TrimSpace(target) != "" && strings.TrimSpace(target) != "account" {
		return Settings{Disabled: true}, ctx.Err()
	}
	if raw, ok := s.Lookup(ActionKey); ok {
		val := strings.ToLower(strings.TrimSpace(raw))
		if val != ActionInspect && val != ActionRecover {
			return Settings{}, &config.FieldError{Field: ActionKey}
		}
		cfg.Action = val
	}
	if raw, ok := s.Lookup(UIDKey); ok && strings.TrimSpace(raw) != "" {
		uid, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || uid < 1 {
			return Settings{}, &config.FieldError{Field: UIDKey}
		}
		cfg.UID = uid
	}
	if raw, ok := s.Lookup(EmailKey); ok && strings.TrimSpace(raw) != "" {
		email := strings.TrimSpace(raw)
		if !identifier.Email.MatchString(email) {
			return Settings{}, &config.FieldError{Field: EmailKey}
		}
		cfg.Email = email
	}
	if cfg.UID > 0 && cfg.Email != "" {
		return Settings{}, &config.FieldError{Field: EmailKey}
	}
	if raw, ok := s.Lookup(GrantSuperAdminKey); ok && strings.TrimSpace(raw) != "" {
		b, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil || (cfg.Action != ActionRecover && b) {
			return Settings{}, &config.FieldError{Field: GrantSuperAdminKey}
		}
		cfg.GrantSuperAdmin = b
	}
	if raw, ok := s.Lookup(NewPasswordKey); ok && raw != "" {
		if cfg.Action != ActionRecover || len(raw) > credentials.MaxPasswordBytes {
			return Settings{}, &config.FieldError{Field: NewPasswordKey}
		}
		cfg.NewPassword = raw
	} else if ok && cfg.Action == ActionRecover {
		return Settings{}, &config.FieldError{Field: NewPasswordKey}
	}
	if raw, ok := s.Lookup(Reset2FAKey); ok && strings.TrimSpace(raw) != "" {
		b, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil || (cfg.Action != ActionRecover && b) {
			return Settings{}, &config.FieldError{Field: Reset2FAKey}
		}
		cfg.Reset2FA = b
	}
	if raw, ok := s.Lookup(NoteKey); ok && strings.TrimSpace(raw) != "" {
		note := strings.TrimSpace(raw)
		if utf8.RuneCountInString(note) > 300 {
			return Settings{}, &config.FieldError{Field: NoteKey}
		}
		cfg.Note = note
	}
	if cfg.Action == ActionRecover && cfg.UID == 0 && cfg.Email == "" {
		return Settings{}, &config.FieldError{Field: UIDKey}
	}
	return cfg, ctx.Err()
}

// AccountSummary holds sanitized account inspection and post-recovery state.
type AccountSummary struct {
	AccountID        string   `json:"accountId"`
	UID              int64    `json:"uid"`
	LifecycleState   string   `json:"lifecycleState"`
	RestrictionState string   `json:"restrictionState"`
	Roles            []string `json:"roles"`
	Factor           string   `json:"factor"`
}

// Report is the structured JSON payload emitted by domains.accounts.ops to stdout.
type Report struct {
	Action            string          `json:"action"`
	OccurredAt        time.Time       `json:"occurredAt"`
	ActiveSuperAdmins int64           `json:"activeSuperAdmins"`
	Account           *AccountSummary `json:"account,omitempty"`
	Recovered         *bool           `json:"recovered,omitempty"`
	Changes           []string        `json:"changes,omitempty"`
	Failure           string          `json:"failure,omitempty"`
}

// Dependencies wires storage, password hashing, clock, audit recorder, and report writer.
type Dependencies struct {
	Settings  Settings
	Store     api.CredentialStore
	Passwords *credentials.Passwords
	PATs      PATRevoker
	Audit     audit.Recorder
	Clock     clock.Source
	Output    io.Writer
}

// Job constructs the one-shot host.Unit for domains.accounts.ops.
func Job(deps Dependencies) (host.Unit, error) {
	if deps.Store == nil || deps.Output == nil {
		return host.Unit{}, errors.New("account ops dependencies unavailable")
	}
	run := func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		nowTime := clock.Now(deps.Clock).UTC()
		nowMillis := nowTime.UnixMilli()
		rep := Report{
			Action:     deps.Settings.Action,
			OccurredAt: nowTime,
		}

		quorumStore, hasQuorum := deps.Store.(api.RoleQuorumStore)
		if hasQuorum {
			count, err := quorumStore.CountActiveWithRole(ctx, policy.RoleSuperAdmin, "", nowMillis)
			if err != nil {
				rep.Failure = "quorum_query_failed"
				return finishReport(deps.Output, rep)
			}
			rep.ActiveSuperAdmins = count
		}

		if deps.Settings.UID == 0 && deps.Settings.Email == "" {
			return finishReport(deps.Output, rep)
		}

		target, uid, err := lookupTarget(ctx, deps.Store, deps.Settings.UID, deps.Settings.Email)
		if err != nil {
			if api.IsMissing(err) {
				rep.Failure = "account_not_found"
			} else {
				rep.Failure = "lookup_failed"
			}
			return finishReport(deps.Output, rep)
		}

		switch deps.Settings.Action {
		case ActionInspect:
			var summary AccountSummary
			populateSummary(&summary, target, uid, nowMillis)
			rep.Account = &summary
			return finishReport(deps.Output, rep)

		case ActionRecover:
			auditEvent := audit.Event{
				Action:  audit.Define("accounts.ops.break_glass"),
				Actor:   audit.Ref("ops", "account-ops"),
				Object:  audit.UID(uid),
				Outcome: audit.Unconfirmed,
			}
			defer func() {
				_ = audit.Emit(ctx, deps.Audit, auditEvent)
			}()

			if target.IsAnonymized() {
				recovered := false
				rep.Recovered = &recovered
				rep.Failure = "account_anonymized"
				auditEvent.Outcome = audit.Denied
				return finishReport(deps.Output, rep)
			}

			changes, recErr := executeRecovery(ctx, deps, target, uid, nowMillis)
			if recErr != nil {
				recovered := false
				rep.Recovered = &recovered
				rep.Changes = changes
				rep.Failure = "recovery_failed"
				auditEvent.Outcome = audit.WriteFailure(recErr)
				return finishReport(deps.Output, rep)
			}

			refreshed, refreshedUID, refreshErr := lookupTarget(ctx, deps.Store, uid, "")
			if refreshErr != nil {
				recovered := false
				rep.Recovered = &recovered
				rep.Changes = changes
				rep.Failure = "verification_failed"
				auditEvent.Outcome = audit.Failed
				return finishReport(deps.Output, rep)
			}
			if hasQuorum {
				if count, qErr := quorumStore.CountActiveWithRole(ctx, policy.RoleSuperAdmin, "", nowMillis); qErr == nil {
					rep.ActiveSuperAdmins = count
				}
			}
			var summary AccountSummary
			populateSummary(&summary, refreshed, refreshedUID, nowMillis)
			rep.Account = &summary
			rep.Changes = changes
			recovered := true
			rep.Recovered = &recovered
			if len(changes) == 0 {
				auditEvent.Outcome = audit.Unchanged
			} else {
				auditEvent.Outcome = audit.Succeeded
			}
			return finishReport(deps.Output, rep)

		default:
			return errors.New("invalid account ops action")
		}
	}
	return host.Unit{ID: "domains.accounts.ops", Start: run}, nil
}

func executeRecovery(ctx context.Context, deps Dependencies, target api.Credentials, uid int64, now int64) ([]string, error) {
	var changes []string
	lmStore, hasLM := deps.Store.(api.LifecycleManagerStore)

	if target.IsDeactivating() {
		if !hasLM {
			return changes, errors.New("lifecycle store unavailable")
		}
		cancelled, err := lmStore.CancelDeactivation(ctx, target.UUID, now)
		if err != nil {
			return changes, err
		}
		if !cancelled {
			if _, err := lmStore.ClearMemorialized(ctx, uid, actorBreakGlass, now); err != nil {
				return changes, err
			}
		}
		changes = append(changes, "deactivation_cancelled")
	} else if target.IsMemorialized() {
		if !hasLM {
			return changes, errors.New("lifecycle store unavailable")
		}
		if _, err := lmStore.ClearMemorialized(ctx, uid, actorBreakGlass, now); err != nil {
			return changes, err
		}
		changes = append(changes, "memorial_cleared")
	}

	if target.IsBanned(now) || target.IsMuted(now) || (target.RestrictionState != "" && target.RestrictionState != "active") {
		if _, err := deps.Store.ClearRestriction(ctx, uid, actorBreakGlass, now); err != nil {
			return changes, err
		}
		changes = append(changes, "restriction_cleared")
	}

	if deps.Settings.GrantSuperAdmin && !hasRoleCaseInsensitive(target.Roles, policy.RoleSuperAdmin) {
		roleStore, ok := deps.Store.(api.Roles)
		if !ok {
			return changes, errors.New("role store unavailable")
		}
		nextRoles := slices.Clone(target.Roles)
		if len(nextRoles) == 0 {
			nextRoles = append(nextRoles, policy.RoleUser)
		}
		nextRoles = append(nextRoles, policy.RoleSuperAdmin)
		if err := roleStore.SetRoles(ctx, target.UUID, nextRoles, now); err != nil {
			return changes, err
		}
		changes = append(changes, "super_admin_granted")
	}

	revokeSessions := false
	currentFactor := strings.TrimSpace(target.Factor)
	if deps.Settings.Reset2FA && currentFactor != "" && currentFactor != "none" {
		factors, ok := deps.Store.(api.Factors)
		if !ok {
			return changes, errors.New("factor store unavailable")
		}
		if err := factors.DisableFactor(ctx, target.UUID, "", target.Password, currentFactor, now); err != nil {
			return changes, err
		}
		target.Factor = "none"
		changes = append(changes, "2fa_reset")
		revokeSessions = true
	}

	if deps.Settings.NewPassword != "" {
		hash, err := deps.Passwords.Hash(ctx, deps.Settings.NewPassword)
		if err != nil {
			return changes, err
		}
		token, err := credentials.NewOpaqueToken()
		if err != nil {
			return changes, err
		}
		if err := deps.Store.SetPassword(ctx, target, hash, token, "", now); err != nil {
			return changes, err
		}
		changes = append(changes, "password_rotated")
		revokeSessions = true
	}

	if revokeSessions {
		if err := deps.Store.RevokeAllSessions(ctx, target.UUID, "", now); err != nil {
			return changes, err
		}
		changes = append(changes, "sessions_revoked")
		if deps.PATs != nil {
			if err := deps.PATs.RevokeAllForAccount(ctx, target.UUID, now); err != nil {
				return changes, err
			}
			changes = append(changes, "pats_revoked")
		}
	}

	return changes, nil
}

func lookupTarget(ctx context.Context, store api.CredentialStore, uid int64, email string) (api.Credentials, int64, error) {
	if uid > 0 {
		idLookup, ok := store.(api.IdentifierLookup)
		if !ok {
			return api.Credentials{}, 0, errors.New("uid lookup unavailable")
		}
		cred, err := idLookup.ByUID(ctx, uid)
		if err != nil {
			return api.Credentials{}, 0, err
		}
		resolvedUID := uid
		if cred.UID != nil && *cred.UID > 0 {
			resolvedUID = *cred.UID
		}
		return cred, resolvedUID, nil
	}
	cred, err := store.ByEmail(ctx, email)
	if err != nil {
		return api.Credentials{}, 0, err
	}
	var resolvedUID int64
	if cred.UID != nil {
		resolvedUID = *cred.UID
	}
	return cred, resolvedUID, nil
}

func populateSummary(dst *AccountSummary, cred api.Credentials, uid int64, now int64) {
	restriction := "active"
	if cred.IsBanned(now) {
		restriction = "banned"
	} else if cred.IsMuted(now) {
		restriction = "muted"
	}
	factor := strings.TrimSpace(cred.Factor)
	if factor == "" {
		factor = "none"
	}
	roles := slices.Clone(cred.Roles)
	if roles == nil {
		roles = []string{}
	}
	*dst = AccountSummary{
		AccountID:        cred.UUID,
		UID:              uid,
		LifecycleState:   cred.EffectiveLifecycleState(),
		RestrictionState: restriction,
		Roles:            roles,
		Factor:           factor,
	}
}

func hasRoleCaseInsensitive(roles []string, role string) bool {
	for _, r := range roles {
		if strings.EqualFold(strings.TrimSpace(r), role) {
			return true
		}
	}
	return false
}

func finishReport(w io.Writer, rep Report) error {
	if err := json.NewEncoder(w).Encode(rep); err != nil {
		return errors.New("account ops report unavailable")
	}
	if rep.Failure != "" {
		return errors.New("account ops failed: " + rep.Failure)
	}
	return nil
}
