// Package httpapi implements HTTP endpoints for WebAuthn / Passkey (FIDO2)
// credential lifecycle management and passwordless sign-in ceremonies.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/fido"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/locales"
)

const (
	maxLabelRunes             = 64
	maxRequestBodyBytes       = 64 << 10
	defaultSessionCookieTTL   = 30 * 24 * time.Hour
	defaultElevatedSessionTTL = 15 * time.Minute
)

var (
	auditPasskeyRegister     = audit.Define("passkeys.register")
	auditPasskeyDelete       = audit.Define("passkeys.delete")
	auditPasskeyLogin        = audit.Define("passkeys.login")
	auditPasskeyElevate      = audit.Define("passkeys.elevate")
	auditPasskeyCloneWarning = audit.Define("passkeys.clone_warning")
	auditPasskeyAdminDelete  = audit.Define("passkeys.admin.delete")
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireBearerOnly(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// GovernanceGuard structurally matches accounts.governance-guard@1.0.0.
type GovernanceGuard interface {
	CheckTargetAction(ctx context.Context, actorAccountID string, targetUID int64, action string) (string, error)
}

// CookiePolicy structurally matches sessionguard.cookies@1.
type CookiePolicy interface {
	SetSession(w http.ResponseWriter, rawToken string, ttl time.Duration)
}

// Handlers binds all HTTP routes owned by domains.passkeys.
type Handlers struct {
	Static        config.StaticSettings
	Store         api.Store
	SessionIssuer api.SessionIssuer
	Accounts      api.AccountDirectory
	RuntimeCfg    runtimecfg.Reader
	Guard         Guard
	Cookies       CookiePolicy
	Responder     transport.Responder
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
	Governance    GovernanceGuard
}

// Register contributes all HTTP routes owned by domains.passkeys.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/me/passkeys/register/begin", Handle: h.Guard.RequireActiveSession(h.registerBegin)},
		{Method: http.MethodPost, Path: "/api/v1/me/passkeys/register/finish", Handle: h.Guard.RequireActiveSession(h.registerFinish)},
		{Method: http.MethodGet, Path: "/api/v1/me/passkeys", Handle: h.Guard.RequireSession(h.listMyPasskeys)},
		{Method: http.MethodPatch, Path: "/api/v1/me/passkeys/{credentialId}", Handle: h.Guard.RequireActiveSession(h.renameMyPasskey)},
		{Method: http.MethodDelete, Path: "/api/v1/me/passkeys/{credentialId}", Handle: h.Guard.RequireActiveSession(h.deleteMyPasskey)},
		{Method: http.MethodPost, Path: "/api/v1/auth/passkeys/login/begin", Handle: http.HandlerFunc(h.loginBegin)},
		{Method: http.MethodPost, Path: "/api/v1/auth/passkeys/login/finish", Handle: http.HandlerFunc(h.loginFinish)},
		{Method: http.MethodPost, Path: "/api/v1/auth/passkeys/elevate/begin", Handle: h.Guard.RequireSession(h.elevateBegin)},
		{Method: http.MethodPost, Path: "/api/v1/auth/passkeys/elevate/finish", Handle: h.Guard.RequireSession(h.elevateFinish)},
		{Method: http.MethodGet, Path: "/api/v1/admin/users/{uid}/passkeys", Permission: "admin.users.read", Handle: h.Guard.RequirePermission("admin.users.read", h.adminListUserPasskeys)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/users/{uid}/passkeys/{credentialId}", Permission: "admin.accounts.moderate", Handle: h.Guard.RequireBearerOnly("admin.accounts.moderate", h.adminDeleteUserPasskey)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "passkeys"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func resolveBearerDelivery(rawDelivery, rawClientPlatform string) (bearer bool, valid bool) {
	td := strings.ToLower(strings.TrimSpace(rawDelivery))
	if td != "" && td != "cookie" && td != "bearer" {
		return false, false
	}
	switch strings.ToLower(strings.TrimSpace(rawClientPlatform)) {
	case "android", "desktop", "ios", "native":
		return true, true
	}
	return td == "bearer", true
}

func (h Handlers) now() time.Time {
	return clock.Now(h.Clock).UTC()
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg, h.Static.RPName)
}

func (h Handlers) rpConfig(cfg config.Settings) fido.RPConfig {
	return fido.RPConfig{
		RPID:                  h.Static.RPID,
		RPDisplayName:         cfg.RPDisplayName,
		RPOrigins:             h.Static.RPOrigins,
		UserVerification:      cfg.UserVerification,
		AttestationPreference: cfg.AttestationPreference,
		ChallengeTTL:          time.Duration(cfg.ChallengeTTLSeconds) * time.Second,
	}
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil)
}

func (h Handlers) writeErrParams(w http.ResponseWriter, r *http.Request, status int, code string, params map[string]any) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, params)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfterSeconds int) {
	if retryAfterSeconds < 1 {
		retryAfterSeconds = 1
	}
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfterSeconds, "passkeys.rate_limited", nil)
}

func (h Handlers) admitInteraction(w http.ResponseWriter, r *http.Request, accountID string) (func(), bool) {
	release, allowed, retrySec := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(accountID))
	if !allowed {
		h.writeRateLimited(w, r, retrySec)
		return nil, false
	}
	return release, true
}

func (h Handlers) admitPublicLogin(w http.ResponseWriter, r *http.Request) (func(), bool) {
	if !admission.AllowOrigin(r.Context(), h.Admission, admission.Login) {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.origin_denied")
		return nil, false
	}
	release, allowed, retrySec := admission.BeginWithRetry(r.Context(), h.Admission, admission.Login, admission.Subject{})
	if !allowed {
		h.writeRateLimited(w, r, retrySec)
		return nil, false
	}
	return release, true
}

func (h Handlers) decodeRequiredJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes+1))
	if err != nil || len(raw) > maxRequestBodyBytes || len(bytes.TrimSpace(raw)) == 0 {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return false
	}
	return true
}

func (h Handlers) decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		return true
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes+1))
	if err != nil || len(raw) > maxRequestBodyBytes {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return false
	}
	return true
}

func (h Handlers) resolveUserDisplay(ctx context.Context, accountID string, uid int64) (string, string) {
	if h.Accounts != nil {
		if acct, found, err := h.Accounts.ByAccountID(ctx, accountID); err == nil && found {
			if email := strings.TrimSpace(acct.Email); email != "" {
				return email, email
			}
			if acct.UID > 0 {
				label := fmt.Sprintf("uid-%d", acct.UID)
				return label, label
			}
		}
	}
	if uid > 0 {
		label := fmt.Sprintf("uid-%d", uid)
		return label, label
	}
	return accountID, accountID
}

func (h Handlers) registerBegin(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitInteraction(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if p.AuthMethod == access.AuthPAT {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.session_required")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	var empty struct{}
	if !h.decodeOptionalJSON(w, r, &empty) {
		return
	}

	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.disabled")
		return
	}

	existing, err := h.Store.ListCredentialsByAccount(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	if len(existing) >= cfg.MaxCredentialsPerAccount {
		h.writeErr(w, r, http.StatusConflict, "passkeys.limit_reached")
		return
	}

	name, displayName := h.resolveUserDisplay(r.Context(), p.AccountID, p.UID)
	begin, err := fido.BeginRegistration(h.rpConfig(cfg), fido.UserInfo{
		AccountID:   p.AccountID,
		Name:        name,
		DisplayName: displayName,
		Credentials: existing,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	now := h.now()
	expiresAt := now.Add(time.Duration(cfg.ChallengeTTLSeconds) * time.Second)
	ch, err := h.Store.CreateChallenge(r.Context(), api.ChallengeKindRegistration, p.AccountID, string(begin.SessionDataJSON), expiresAt, now.UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	h.Responder.OK(w, r, beginCeremonyResponse{
		ChallengeID: ch.ChallengeID,
		PublicKey:   json.RawMessage(begin.PublicKeyJSON),
		ExpiresAt:   ch.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (h Handlers) registerFinish(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitInteraction(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if p.AuthMethod == access.AuthPAT {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.session_required")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.disabled")
		return
	}

	var req registerFinishRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	challengeID := strings.TrimSpace(req.ChallengeID)
	credJSON := bytes.TrimSpace(req.Credential)
	if challengeID == "" || len(credJSON) == 0 || credJSON[0] != '{' {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return
	}
	label := strings.TrimSpace(req.Label)
	if utf8.RuneCountInString(label) > maxLabelRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "passkeys.invalid_label")
		return
	}

	now := h.now()
	ch, err := h.Store.ConsumeChallenge(r.Context(), challengeID, api.ChallengeKindRegistration, p.AccountID, now)
	if err != nil {
		if errors.Is(err, api.ErrChallengeInvalid) {
			h.writeErr(w, r, http.StatusBadRequest, "passkeys.challenge_invalid")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	name, displayName := h.resolveUserDisplay(r.Context(), p.AccountID, p.UID)
	rec, err := fido.FinishRegistration(h.rpConfig(cfg), fido.UserInfo{
		AccountID:   p.AccountID,
		Name:        name,
		DisplayName: displayName,
	}, ch.SessionDataJSON, credJSON)
	if err != nil {
		if errors.Is(err, fido.ErrMisconfigured) {
			h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
			return
		}
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.verification_failed")
		return
	}

	rec.Label = label
	rec.CreatedAt = now.UnixMilli()
	rec.LastUsedAt = 0

	saved, err := h.Store.CreateCredential(r.Context(), api.CreateCredentialInput{
		Credential: rec,
		MaxPerUser: cfg.MaxCredentialsPerAccount,
	})
	if err != nil {
		switch {
		case errors.Is(err, api.ErrLimitReached):
			h.writeErr(w, r, http.StatusConflict, "passkeys.limit_reached")
		case errors.Is(err, api.ErrDuplicateCredential):
			h.writeErr(w, r, http.StatusConflict, "passkeys.duplicate_credential")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		}
		return
	}

	// Audit sink reports its own durability failures; do not discard a committed passkey registration.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditPasskeyRegister,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("passkey", saved.CredentialID),
		Outcome: audit.Succeeded,
	})

	h.Responder.Created(w, r, toPasskeyItemDTO(saved))
}

func (h Handlers) listMyPasskeys(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	records, err := h.Store.ListCredentialsByAccount(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	items := make([]passkeyItemDTO, 0, len(records))
	for _, rec := range records {
		items = append(items, toPasskeyItemDTO(rec))
	}
	h.Responder.OK(w, r, passkeyListResponse{Items: items})
}

func (h Handlers) renameMyPasskey(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitInteraction(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if p.AuthMethod == access.AuthPAT {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.session_required")
		return
	}
	credentialID := strings.TrimSpace(r.PathValue("credentialId"))
	if credentialID == "" {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	var req renamePasskeyRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	label := strings.TrimSpace(req.Label)
	if label == "" || utf8.RuneCountInString(label) > maxLabelRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "passkeys.invalid_label")
		return
	}

	updated, err := h.Store.RenameCredential(r.Context(), p.AccountID, credentialID, label)
	if err != nil {
		if errors.Is(err, api.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "passkeys.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	h.Responder.OK(w, r, toPasskeyItemDTO(updated))
}

func (h Handlers) deleteMyPasskey(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitInteraction(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if p.AuthMethod == access.AuthPAT {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.session_required")
		return
	}
	credentialID := strings.TrimSpace(r.PathValue("credentialId"))
	if credentialID == "" {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	if err := h.Store.DeleteCredential(r.Context(), p.AccountID, credentialID); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "passkeys.not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	// Audit sink reports its own durability failures; do not mask a committed passkey deletion.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditPasskeyDelete,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("passkey", credentialID),
		Outcome: audit.Succeeded,
	})

	h.Responder.NoContent(w, r)
}

func (h Handlers) loginBegin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitPublicLogin(w, r)
	if !ok {
		return
	}
	defer release()

	if h.Store == nil || h.SessionIssuer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.disabled")
		return
	}

	var req loginBeginRequest
	if !h.decodeOptionalJSON(w, r, &req) {
		return
	}
	identifier := strings.TrimSpace(req.Identifier)

	var (
		begin     fido.BeginResult
		accountID string
		err       error
	)
	if identifier == "" {
		if !cfg.AllowDiscoverableLogin {
			h.writeErr(w, r, http.StatusForbidden, "passkeys.discoverable_disabled")
			return
		}
		begin, err = fido.BeginDiscoverableLogin(h.rpConfig(cfg))
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
			return
		}
	} else {
		acct, found, lookupErr := h.SessionIssuer.LookupByIdentifier(r.Context(), identifier)
		if lookupErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
			return
		}
		if !found || strings.TrimSpace(acct.AccountID) == "" {
			h.writeErr(w, r, http.StatusNotFound, "passkeys.no_credentials")
			return
		}
		creds, listErr := h.Store.ListCredentialsByAccount(r.Context(), acct.AccountID)
		if listErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
			return
		}
		if len(creds) == 0 {
			h.writeErr(w, r, http.StatusNotFound, "passkeys.no_credentials")
			return
		}
		accountID = acct.AccountID
		name := strings.TrimSpace(acct.Email)
		if name == "" {
			name = fmt.Sprintf("uid-%d", acct.UID)
		}
		begin, err = fido.BeginLogin(h.rpConfig(cfg), fido.UserInfo{
			AccountID:   acct.AccountID,
			Name:        name,
			DisplayName: name,
			Credentials: creds,
		})
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
			return
		}
	}

	now := h.now()
	expiresAt := now.Add(time.Duration(cfg.ChallengeTTLSeconds) * time.Second)
	ch, err := h.Store.CreateChallenge(r.Context(), api.ChallengeKindLogin, accountID, string(begin.SessionDataJSON), expiresAt, now.UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	h.Responder.OK(w, r, beginCeremonyResponse{
		ChallengeID: ch.ChallengeID,
		PublicKey:   json.RawMessage(begin.PublicKeyJSON),
		ExpiresAt:   ch.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (h Handlers) loginFinish(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitPublicLogin(w, r)
	if !ok {
		return
	}
	defer release()

	if h.Store == nil || h.SessionIssuer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.disabled")
		return
	}

	var req loginFinishRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	challengeID := strings.TrimSpace(req.ChallengeID)
	credJSON := bytes.TrimSpace(req.Credential)
	if challengeID == "" || len(credJSON) == 0 || credJSON[0] != '{' {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return
	}
	bearerMode, validDelivery := resolveBearerDelivery(req.TokenDelivery, r.Header.Get("X-Client-Platform"))
	if !validDelivery {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "passkeys.invalid_token_delivery")
		return
	}

	now := h.now()
	ch, err := h.Store.ConsumeChallenge(r.Context(), challengeID, api.ChallengeKindLogin, "", now)
	if err != nil {
		if errors.Is(err, api.ErrChallengeInvalid) {
			h.writeErr(w, r, http.StatusBadRequest, "passkeys.challenge_invalid")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	var assertion fido.AssertionResult
	if ch.AccountID != "" {
		creds, listErr := h.Store.ListCredentialsByAccount(r.Context(), ch.AccountID)
		if listErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
			return
		}
		if len(creds) == 0 {
			h.writeErr(w, r, http.StatusUnauthorized, "passkeys.verification_failed")
			return
		}
		assertion, err = fido.FinishLogin(h.rpConfig(cfg), fido.UserInfo{
			AccountID:   ch.AccountID,
			Name:        ch.AccountID,
			DisplayName: ch.AccountID,
			Credentials: creds,
		}, ch.SessionDataJSON, credJSON)
	} else {
		if !cfg.AllowDiscoverableLogin {
			h.writeErr(w, r, http.StatusForbidden, "passkeys.discoverable_disabled")
			return
		}
		lookup := func(credentialID, userHandleAccountID string) (fido.UserInfo, error) {
			rec, found, findErr := h.Store.FindCredentialByID(r.Context(), credentialID)
			if findErr != nil {
				return fido.UserInfo{}, findErr
			}
			if !found || rec.AccountID == "" {
				return fido.UserInfo{}, api.ErrNotFound
			}
			if userHandleAccountID != "" && userHandleAccountID != rec.AccountID {
				return fido.UserInfo{}, errors.New("user handle mismatch")
			}
			return fido.UserInfo{
				AccountID:   rec.AccountID,
				Name:        rec.AccountID,
				DisplayName: rec.AccountID,
				Credentials: []api.CredentialRecord{rec},
			}, nil
		}
		assertion, err = fido.FinishDiscoverableLogin(h.rpConfig(cfg), lookup, ch.SessionDataJSON, credJSON)
	}
	if err != nil {
		if errors.Is(err, fido.ErrMisconfigured) {
			h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
			return
		}
		h.writeErr(w, r, http.StatusUnauthorized, "passkeys.verification_failed")
		return
	}

	nowMs := now.UnixMilli()
	if assertion.CloneWarning {
		// Persist clone flag so subsequent attempts remain rejected even if signCount jumps later.
		_ = h.Store.RecordAssertion(r.Context(), api.AssertionUpdate{
			CredentialID: assertion.CredentialID,
			SignCount:    assertion.SignCount,
			CloneWarning: true,
			BackupState:  assertion.BackupState,
			UserPresent:  assertion.UserPresent,
			UserVerified: assertion.UserVerified,
			LastUsedAt:   0,
		})
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditPasskeyCloneWarning,
			Actor:   audit.UUID(assertion.AccountID),
			Object:  audit.Ref("passkey", assertion.CredentialID),
			Outcome: audit.Denied,
		})
		h.writeErr(w, r, http.StatusForbidden, "passkeys.cloned_credential")
		return
	}

	if err := h.Store.RecordAssertion(r.Context(), api.AssertionUpdate{
		CredentialID: assertion.CredentialID,
		SignCount:    assertion.SignCount,
		CloneWarning: false,
		BackupState:  assertion.BackupState,
		UserPresent:  assertion.UserPresent,
		UserVerified: assertion.UserVerified,
		LastUsedAt:   nowMs,
	}); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	meta := extractSessionMeta(r, h.PeerExtractor, h.GeoIP, req.DeviceFingerprint)
	res, err := h.SessionIssuer.IssueVerifiedSession(r.Context(), api.SessionIssueInput{
		AccountID:          assertion.AccountID,
		Factor:             "passkey",
		CancelDeactivation: req.CancelDeactivation,
		Locale:             preferredLocale(r),
		TokenDelivery:      req.TokenDelivery,
		ClientPlatform:     r.Header.Get("X-Client-Platform"),
		Meta:               meta,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	switch res.Decision {
	case api.SessionDecisionAuthenticated:
		out := authSessionData{
			AccountID:    res.AccountID,
			UID:          res.UID,
			SessionID:    res.SessionID,
			Factor:       "passkey",
			ExpiresAt:    formatRFC3339Millis(res.ExpiresAt),
			CredentialID: assertion.CredentialID,
		}
		if bearerMode || res.RefreshToken != "" {
			out.AccessToken = res.RawToken
			out.RefreshToken = res.RefreshToken
			if res.RefreshExpiresAt > 0 {
				out.RefreshExpiresAt = formatRFC3339Millis(res.RefreshExpiresAt)
			}
		} else {
			ttl := time.Duration(res.ExpiresAt-nowMs) * time.Millisecond
			if ttl <= 0 {
				ttl = defaultSessionCookieTTL
			}
			if h.Cookies != nil {
				h.Cookies.SetSession(w, res.RawToken, ttl)
			}
		}
		// Audit sink reports its own durability failures; do not discard an authenticated session.
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditPasskeyLogin,
			Actor:   audit.UUID(res.AccountID),
			Object:  audit.Ref("passkey", assertion.CredentialID),
			Outcome: audit.Succeeded,
		})
		h.Responder.OK(w, r, out)
	case api.SessionDecisionInvalidInput:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "passkeys.invalid_token_delivery")
	case api.SessionDecisionAccountBanned:
		if res.BannedUntil != nil && *res.BannedUntil > 0 {
			h.writeErrParams(w, r, http.StatusForbidden, "passkeys.account_banned_until", map[string]any{
				"until": formatRFC3339Millis(*res.BannedUntil),
			})
		} else {
			h.writeErr(w, r, http.StatusForbidden, "passkeys.account_banned")
		}
	case api.SessionDecisionAccountMemorialized:
		h.writeErr(w, r, http.StatusForbidden, "passkeys.account_memorialized")
	case api.SessionDecisionAccountDeactivating:
		h.writeErr(w, r, http.StatusForbidden, "passkeys.account_deactivating")
	case api.SessionDecisionAccountMissing:
		h.writeErr(w, r, http.StatusUnauthorized, "passkeys.verification_failed")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
	}
}

func (h Handlers) elevateBegin(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitInteraction(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if p.AuthMethod == access.AuthPAT {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.session_required")
		return
	}
	if h.Store == nil || h.SessionIssuer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	var empty struct{}
	if !h.decodeOptionalJSON(w, r, &empty) {
		return
	}

	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.disabled")
		return
	}

	creds, err := h.Store.ListCredentialsByAccount(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	if len(creds) == 0 {
		h.writeErr(w, r, http.StatusNotFound, "passkeys.no_credentials")
		return
	}

	name, displayName := h.resolveUserDisplay(r.Context(), p.AccountID, p.UID)
	begin, err := fido.BeginLogin(h.rpConfig(cfg), fido.UserInfo{
		AccountID:   p.AccountID,
		Name:        name,
		DisplayName: displayName,
		Credentials: creds,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	now := h.now()
	expiresAt := now.Add(time.Duration(cfg.ChallengeTTLSeconds) * time.Second)
	ch, err := h.Store.CreateChallenge(r.Context(), api.ChallengeKindElevate, p.AccountID, string(begin.SessionDataJSON), expiresAt, now.UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	h.Responder.OK(w, r, beginCeremonyResponse{
		ChallengeID: ch.ChallengeID,
		PublicKey:   json.RawMessage(begin.PublicKeyJSON),
		ExpiresAt:   ch.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (h Handlers) elevateFinish(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitInteraction(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if p.AuthMethod == access.AuthPAT {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.session_required")
		return
	}
	if h.Store == nil || h.SessionIssuer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "passkeys.disabled")
		return
	}

	var req elevateFinishRequest
	if !h.decodeRequiredJSON(w, r, &req) {
		return
	}
	challengeID := strings.TrimSpace(req.ChallengeID)
	credJSON := bytes.TrimSpace(req.Credential)
	if challengeID == "" || len(credJSON) == 0 || credJSON[0] != '{' {
		h.writeErr(w, r, http.StatusBadRequest, "passkeys.invalid_input")
		return
	}

	now := h.now()
	ch, err := h.Store.ConsumeChallenge(r.Context(), challengeID, api.ChallengeKindElevate, p.AccountID, now)
	if err != nil {
		if errors.Is(err, api.ErrChallengeInvalid) {
			h.writeErr(w, r, http.StatusBadRequest, "passkeys.challenge_invalid")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	creds, err := h.Store.ListCredentialsByAccount(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	if len(creds) == 0 {
		h.writeErr(w, r, http.StatusUnauthorized, "passkeys.verification_failed")
		return
	}

	assertion, err := fido.FinishLogin(h.rpConfig(cfg), fido.UserInfo{
		AccountID:   p.AccountID,
		Name:        p.AccountID,
		DisplayName: p.AccountID,
		Credentials: creds,
	}, ch.SessionDataJSON, credJSON)
	if err != nil {
		if errors.Is(err, fido.ErrMisconfigured) {
			h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
			return
		}
		h.writeErr(w, r, http.StatusUnauthorized, "passkeys.verification_failed")
		return
	}
	if assertion.AccountID != p.AccountID {
		h.writeErr(w, r, http.StatusUnauthorized, "passkeys.verification_failed")
		return
	}

	nowMs := now.UnixMilli()
	if assertion.CloneWarning {
		_ = h.Store.RecordAssertion(r.Context(), api.AssertionUpdate{
			CredentialID: assertion.CredentialID,
			SignCount:    assertion.SignCount,
			CloneWarning: true,
			BackupState:  assertion.BackupState,
			UserPresent:  assertion.UserPresent,
			UserVerified: assertion.UserVerified,
			LastUsedAt:   0,
		})
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditPasskeyCloneWarning,
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("passkey", assertion.CredentialID),
			Outcome: audit.Denied,
		})
		h.writeErr(w, r, http.StatusForbidden, "passkeys.cloned_credential")
		return
	}

	if err := h.Store.RecordAssertion(r.Context(), api.AssertionUpdate{
		CredentialID: assertion.CredentialID,
		SignCount:    assertion.SignCount,
		CloneWarning: false,
		BackupState:  assertion.BackupState,
		UserPresent:  assertion.UserPresent,
		UserVerified: assertion.UserVerified,
		LastUsedAt:   nowMs,
	}); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	meta := extractSessionMeta(r, h.PeerExtractor, h.GeoIP, req.DeviceFingerprint)
	res, err := h.SessionIssuer.IssueElevatedSession(r.Context(), api.SessionIssueInput{
		AccountID: p.AccountID,
		Factor:    "passkey",
		Locale:    preferredLocale(r),
		Meta:      meta,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}

	switch res.Decision {
	case api.SessionDecisionAuthenticated:
		ttlSeconds := (res.ExpiresAt - nowMs) / 1000
		if ttlSeconds <= 0 {
			ttlSeconds = int64(defaultElevatedSessionTTL / time.Second)
		}
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditPasskeyElevate,
			Actor:   audit.UUID(res.AccountID),
			Object:  audit.Ref("passkey", assertion.CredentialID),
			Outcome: audit.Succeeded,
		})
		h.Responder.Created(w, r, elevatedSessionData{
			AccountID:    res.AccountID,
			UID:          res.UID,
			SessionID:    res.SessionID,
			BearerToken:  res.RawToken,
			Factor:       "passkey",
			ExpiresAt:    formatRFC3339Millis(res.ExpiresAt),
			TTLSeconds:   ttlSeconds,
			CredentialID: assertion.CredentialID,
		})
	case api.SessionDecisionAccountBanned:
		if res.BannedUntil != nil && *res.BannedUntil > 0 {
			h.writeErrParams(w, r, http.StatusForbidden, "passkeys.account_banned_until", map[string]any{
				"until": formatRFC3339Millis(*res.BannedUntil),
			})
		} else {
			h.writeErr(w, r, http.StatusForbidden, "passkeys.account_banned")
		}
	case api.SessionDecisionAccountMemorialized:
		h.writeErr(w, r, http.StatusForbidden, "passkeys.account_memorialized")
	case api.SessionDecisionAccountDeactivating:
		h.writeErr(w, r, http.StatusForbidden, "passkeys.account_deactivating")
	case api.SessionDecisionAccountMissing:
		h.writeErr(w, r, http.StatusUnauthorized, "passkeys.verification_failed")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
	}
}
