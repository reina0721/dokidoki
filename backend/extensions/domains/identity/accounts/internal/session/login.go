package session

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/signin"
)

// DefaultSessionTTL is the sliding/absolute lifetime for a newly issued session (30 days).
const DefaultSessionTTL = 30 * 24 * time.Hour

// ElevatedSessionTTL is the short lifetime for a step-up Bearer session (15 minutes).
const ElevatedSessionTTL = 15 * time.Minute

func isPositiveDigits(s string) bool {
	if len(s) == 0 || s[0] < '1' || s[0] > '9' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isValidUsernameCandidate(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (s *Accounts) resolveAccountByIdentifier(ctx context.Context, rawIdentifier string) (record api.Credentials, found bool, invalid bool, err error) {
	raw := strings.TrimSpace(rawIdentifier)
	if raw == "" {
		return api.Credentials{}, false, true, nil
	}
	if strings.Contains(raw, "@") {
		if !identifier.Email.MatchString(raw) {
			return api.Credentials{}, false, true, nil
		}
		rec, lookupErr := s.Store.ByEmail(ctx, raw)
		if api.IsMissing(lookupErr) {
			return api.Credentials{}, false, false, nil
		}
		if lookupErr != nil {
			return api.Credentials{}, false, false, lookupErr
		}
		return rec, true, false, nil
	}
	if isPositiveDigits(raw) {
		uid, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || uid <= 0 {
			return api.Credentials{}, false, true, nil
		}
		idLookup, ok := s.Store.(api.IdentifierLookup)
		if !ok {
			return api.Credentials{}, false, false, nil
		}
		rec, lookupErr := idLookup.ByUID(ctx, uid)
		if api.IsMissing(lookupErr) {
			return api.Credentials{}, false, false, nil
		}
		if lookupErr != nil {
			return api.Credentials{}, false, false, lookupErr
		}
		return rec, true, false, nil
	}
	if !isValidUsernameCandidate(raw) {
		return api.Credentials{}, false, true, nil
	}
	if s.UsernameLookup == nil {
		return api.Credentials{}, false, false, nil
	}
	match, exists, lookupErr := s.UsernameLookup.ResolveByUsername(ctx, raw)
	if lookupErr != nil {
		return api.Credentials{}, false, false, lookupErr
	}
	if !exists || strings.TrimSpace(match.AccountID) == "" {
		return api.Credentials{}, false, false, nil
	}
	rec, acctErr := s.Store.ByAccountID(ctx, match.AccountID)
	if api.IsMissing(acctErr) {
		return api.Credentials{}, false, false, nil
	}
	if acctErr != nil {
		return api.Credentials{}, false, false, acctErr
	}
	return rec, true, false, nil
}

func normalizeSessionMeta(meta api.SessionMeta, userAgent, deviceFingerprint string) api.SessionMeta {
	if meta.UserAgent == "" {
		meta.UserAgent = userAgent
	}
	if meta.DeviceFingerprint == "" {
		meta.DeviceFingerprint = strings.TrimSpace(deviceFingerprint)
	}
	return meta
}

func displayRegion(meta api.SessionMeta) string {
	if meta.GeoRegion != "" {
		return meta.GeoRegion
	}
	if meta.GeoCity != "" {
		return meta.GeoCity
	}
	return meta.GeoCountry
}

func isAnomalousLogin(prior []api.SessionSignal, current api.SessionMeta) bool {
	if len(prior) == 0 {
		return false
	}
	if current.DeviceFingerprint != "" {
		seenDevice := false
		for _, p := range prior {
			if p.DeviceFingerprint != "" && p.DeviceFingerprint == current.DeviceFingerprint {
				seenDevice = true
				break
			}
		}
		if !seenDevice {
			return true
		}
	}
	if current.GeoCountry != "" || current.GeoRegion != "" {
		seenLocation := false
		for _, p := range prior {
			if p.GeoCountry == current.GeoCountry && p.GeoRegion == current.GeoRegion {
				seenLocation = true
				break
			}
		}
		if !seenLocation {
			return true
		}
	}
	return false
}

func (s *Accounts) issueSessionAndAlerts(ctx context.Context, record api.Credentials, meta api.SessionMeta, locale string, now int64) (string, string, int64, error) {
	sessionID, rawToken, expiresAt, _, _, err := s.issueDualModeSessionAndAlerts(ctx, record, meta, locale, now, false)
	return sessionID, rawToken, expiresAt, err
}

func (s *Accounts) issueDualModeSessionAndAlerts(ctx context.Context, record api.Credentials, meta api.SessionMeta, locale string, now int64, bearer bool) (string, string, int64, string, int64, error) {
	var prior []api.SessionSignal
	secStore, hasSec := s.Store.(api.SessionSecurityStore)
	if hasSec {
		// Best-effort read of prior session signals; never block login if anomaly history lookup fails.
		if rows, err := secStore.ListRecentSessionSignals(ctx, record.UUID, 50); err == nil {
			prior = rows
		}
	}
	rawToken, err := credentials.NewOpaqueToken()
	if err != nil {
		return "", "", 0, "", 0, err
	}
	var (
		sessionID        string
		expiresAt        int64
		rawRefreshToken  string
		refreshExpiresAt int64
	)
	if bearer {
		rtStore, hasRT := s.Store.(api.RefreshTokenStore)
		if !hasRT {
			return "", "", 0, "", 0, errors.New("refresh token store unavailable")
		}
		rawRefreshToken, err = credentials.NewOpaqueToken()
		if err != nil {
			return "", "", 0, "", 0, err
		}
		expiresAt = now + api.BearerAccessTokenTTL.Milliseconds()
		refreshExpiresAt = now + api.RefreshTokenTTL.Milliseconds()
		meta.SessionKind = ""
		sessionID, _, err = rtStore.CreateBearerSessionWithMeta(ctx, record.UUID, *record.UID, rawToken, rawRefreshToken, meta, now, expiresAt, refreshExpiresAt)
	} else {
		expiresAt = now + DefaultSessionTTL.Milliseconds()
		if hasSec {
			sessionID, err = secStore.CreateSessionWithMeta(ctx, record.UUID, *record.UID, rawToken, meta, now, expiresAt)
		} else {
			sessionID, err = s.Store.CreateSession(ctx, record.UUID, *record.UID, rawToken, meta.UserAgent, now, expiresAt)
		}
	}
	if err != nil {
		return "", "", 0, "", 0, err
	}
	if isAnomalousLogin(prior, meta) {
		audit.Emit(ctx, s.Audit, audit.Event{
			Action:  audit.Define("accounts.login.alert"),
			Actor:   audit.UUID(record.UUID),
			Object:  audit.Ref("session", sessionID),
			Outcome: audit.Succeeded,
		})
		if s.SecurityAlert != nil && record.Email != "" {
			_ = s.SecurityAlert.SendLoginAlert(ctx, LoginAlertInput{ // best-effort anomalous login alert must not fail authenticated session
				RecipientEmail: record.Email,
				Locale:         locale,
				MaskedIP:       meta.MaskedIP,
				Region:         displayRegion(meta),
				UserAgent:      meta.UserAgent,
				OccurredAt:     time.UnixMilli(now).UTC().Format(time.RFC3339),
			})
		}
	}
	if s.ActiveRegion != nil && (meta.GeoCountry != "" || meta.GeoRegion != "") {
		_ = s.ActiveRegion.TouchActiveRegion(ctx, record.UUID, meta.GeoCountry, displayRegion(meta), now) // best-effort profile active IP region refresh does not affect authentication
	}
	return sessionID, rawToken, expiresAt, rawRefreshToken, refreshExpiresAt, nil
}

func (s *Accounts) cancelDeactivationOnLogin(ctx context.Context, accountID string, now int64) (bool, error) {
	lmStore, ok := s.Store.(api.LifecycleManagerStore)
	if !ok {
		return false, nil
	}
	canceled, err := lmStore.CancelDeactivation(ctx, accountID, now)
	if err != nil || !canceled {
		return canceled, err
	}
	if s.Enqueuer != nil {
		_ = s.Enqueuer.CancelByDedupe(ctx, DeactivationDedupeKey(accountID)) // best-effort pending job cancellation; finalize handler re-checks DB state atomically
	}
	audit.Emit(ctx, s.Audit, audit.Event{
		Action:  audit.Define("accounts.deactivation.cancel"),
		Actor:   audit.UUID(accountID),
		Object:  audit.Ref("account", accountID),
		Outcome: audit.Succeeded,
	})
	return true, nil
}

func (s *Accounts) Login(ctx context.Context, in signin.Input) signin.Result {
	bearer, validDelivery := api.ResolveTokenDelivery(in.TokenDelivery, in.ClientPlatform)
	if !validDelivery {
		return signin.Result{Decision: signin.InvalidInput}
	}
	target := strings.TrimSpace(in.Identifier)
	if target == "" {
		target = strings.TrimSpace(in.Email)
	}
	if target == "" || in.Password == "" {
		return signin.Result{Decision: signin.InvalidInput}
	}
	if len(in.Password) > credentials.MaxPasswordBytes {
		return signin.Result{Decision: signin.PasswordTooLong}
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Login) {
		return signin.Result{Decision: signin.OriginDenied}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Login, admission.Subject{})
	if !allowed {
		return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: retryAfter}
	}
	defer release()

	record, found, invalid, err := s.resolveAccountByIdentifier(ctx, target)
	if invalid {
		return signin.Result{Decision: signin.InvalidInput}
	}
	if err != nil {
		return signin.Result{Decision: signin.AccountReadFailed, Cause: err}
	}
	if !found || record.IsAnonymized() || record.Password == "" {
		if err := s.Passwords.DummyCompare(ctx, in.Password); errors.Is(err, credentials.ErrPasswordBusy) {
			return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: 1, Cause: err}
		}
		return signin.Result{Decision: signin.AccountMissing, Email: target}
	}
	if record.UUID == "" || record.UID == nil {
		return signin.Result{Decision: signin.CredentialsIncomplete}
	}
	if err := s.Passwords.Compare(ctx, record.Password, in.Password); err != nil {
		reply := signin.Result{Decision: signin.PasswordMismatch, Email: record.Email, PasswordHint: record.PasswordHint}
		if fault.Is(err, credentials.ErrPasswordMismatch) {
			return reply
		}
		if errors.Is(err, credentials.ErrPasswordBusy) {
			return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: 1, Cause: err}
		}
		reply.Decision, reply.Cause = signin.PasswordCheckFailed, err
		return reply
	}
	now := clock.Now(s.Clock).UnixMilli()
	if record.IsMemorialized() {
		return signin.Result{Decision: signin.AccountMemorialized, Email: record.Email}
	}
	if record.IsBanned(now) {
		return signin.Result{Decision: signin.AccountBanned, BannedUntil: record.BannedUntil, Email: record.Email}
	}
	deactivating := record.IsDeactivating()
	if deactivating {
		if record.ScheduledDeletionAt == nil || *record.ScheduledDeletionAt <= now {
			return signin.Result{Decision: signin.AccountMissing, Email: record.Email}
		}
		if !in.CancelDeactivation {
			return signin.Result{
				Decision:            signin.AccountDeactivating,
				ScheduledDeletionAt: record.ScheduledDeletionAt,
				Email:               record.Email,
			}
		}
	}

	factor := "none"
	switch record.Factor {
	case "totp":
		factor = "totp"
		if in.OTP == "" {
			return signin.Result{Decision: signin.TOTPRequired, Factor: factor}
		}
		if err = s.Proofs.VerifyLoginTOTP(ctx, record.UUID, record.Token, in.OTP); err != nil {
			return signin.Result{Decision: signin.TOTPFailed, Factor: factor, Cause: err}
		}
	case "email":
		factor = "email"
		if in.Code == "" {
			return signin.Result{Decision: signin.EmailCodeRequired, Factor: factor}
		}
		if len(in.Code) != 6 {
			return signin.Result{Decision: signin.EmailCodeMalformed, Factor: factor}
		}
		if err = s.Proofs.VerifyEmail(ctx, record.EmailLower, in.Code, "login"); err != nil {
			return signin.Result{Decision: signin.EmailProofFailed, Factor: factor, Cause: err}
		}
	}

	if deactivating && in.CancelDeactivation {
		canceled, cancelErr := s.cancelDeactivationOnLogin(ctx, record.UUID, now)
		if cancelErr != nil {
			return signin.Result{Decision: signin.SessionCreateFailed, Cause: cancelErr}
		}
		if !canceled {
			return signin.Result{Decision: signin.AccountMissing, Email: record.Email}
		}
	}

	meta := normalizeSessionMeta(in.SessionMeta, in.UserAgent, in.DeviceFingerprint)
	sessionID, rawToken, expiresAt, refreshToken, refreshExpiresAt, err := s.issueDualModeSessionAndAlerts(ctx, record, meta, in.Locale, now, bearer)
	if err != nil {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: err}
	}
	return signin.Result{
		Decision:         signin.Authenticated,
		Email:            record.Email,
		UID:              record.UID,
		AccountID:        record.UUID,
		SessionID:        sessionID,
		Bearer:           bearer,
		Token:            rawToken,
		ExpiresAt:        expiresAt,
		RefreshToken:     refreshToken,
		RefreshExpiresAt: refreshExpiresAt,
		Factor:           factor,
	}
}

// LoginWithMagicLink verifies either a single-use email magic-link URL token OR a 6-digit
// passwordless email OTP code (purpose="login") and issues a cookie or bearer session.
func (s *Accounts) LoginWithMagicLink(ctx context.Context, in signin.MagicLinkInput) signin.Result {
	bearer, validDelivery := api.ResolveTokenDelivery(in.TokenDelivery, in.ClientPlatform)
	if !validDelivery {
		return signin.Result{Decision: signin.InvalidInput}
	}
	token := strings.TrimSpace(in.Token)
	email := strings.TrimSpace(in.Email)
	code := strings.TrimSpace(in.Code)
	useToken := token != "" && email == "" && code == ""
	useEmailOTP := token == "" && email != "" && code != ""
	if !useToken && !useEmailOTP {
		return signin.Result{Decision: signin.InvalidInput}
	}
	if useEmailOTP && (!identifier.Email.MatchString(email) || len(code) != 6) {
		return signin.Result{Decision: signin.InvalidInput}
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Login) {
		return signin.Result{Decision: signin.OriginDenied}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Login, admission.Subject{})
	if !allowed {
		return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: retryAfter}
	}
	defer release()

	var (
		record      api.Credentials
		err         error
		factor      string
		auditAction audit.Action
		invalidDec  signin.Decision
	)
	if useToken {
		invalidDec = signin.MagicLinkInvalid
		factor = "magic_link"
		auditAction = audit.Define("accounts.login.magic_link")
		if s.MagicLink == nil {
			return signin.Result{Decision: signin.MagicLinkUnavailable}
		}
		verified, ok, consumeErr := s.MagicLink.ConsumeMagicLink(ctx, token)
		if consumeErr != nil {
			return signin.Result{Decision: signin.AccountReadFailed, Cause: consumeErr}
		}
		if !ok {
			return signin.Result{Decision: signin.MagicLinkInvalid}
		}
		if strings.TrimSpace(verified.AccountID) != "" {
			record, err = s.Store.ByAccountID(ctx, verified.AccountID)
		} else {
			record, err = s.Store.ByEmail(ctx, verified.EmailLowerCase)
		}
	} else {
		invalidDec = signin.EmailProofFailed
		factor = "email"
		auditAction = audit.Define("accounts.login.email_otp")
		if s.Proofs == nil {
			return signin.Result{Decision: signin.MagicLinkUnavailable}
		}
		if proofErr := s.Proofs.VerifyEmail(ctx, strings.ToLower(email), code, "login"); proofErr != nil {
			return signin.Result{Decision: signin.EmailProofFailed, Factor: "email", Cause: proofErr}
		}
		record, err = s.Store.ByEmail(ctx, strings.ToLower(email))
	}

	if api.IsMissing(err) {
		return signin.Result{Decision: invalidDec}
	}
	if err != nil {
		return signin.Result{Decision: signin.AccountReadFailed, Cause: err}
	}
	if record.UUID == "" || record.UID == nil || record.IsAnonymized() {
		return signin.Result{Decision: invalidDec}
	}
	now := clock.Now(s.Clock).UnixMilli()
	if record.IsMemorialized() {
		return signin.Result{Decision: signin.AccountMemorialized, Email: record.Email}
	}
	if record.IsBanned(now) {
		return signin.Result{Decision: signin.AccountBanned, BannedUntil: record.BannedUntil, Email: record.Email}
	}
	if record.IsDeactivating() {
		if record.ScheduledDeletionAt == nil || *record.ScheduledDeletionAt <= now {
			return signin.Result{Decision: invalidDec}
		}
		if !in.CancelDeactivation {
			return signin.Result{
				Decision:            signin.AccountDeactivating,
				ScheduledDeletionAt: record.ScheduledDeletionAt,
				Email:               record.Email,
			}
		}
		canceled, cancelErr := s.cancelDeactivationOnLogin(ctx, record.UUID, now)
		if cancelErr != nil {
			return signin.Result{Decision: signin.SessionCreateFailed, Cause: cancelErr}
		}
		if !canceled {
			return signin.Result{Decision: invalidDec}
		}
	}
	meta := normalizeSessionMeta(in.SessionMeta, in.UserAgent, in.DeviceFingerprint)
	sessionID, rawToken, expiresAt, refreshToken, refreshExpiresAt, err := s.issueDualModeSessionAndAlerts(ctx, record, meta, in.Locale, now, bearer)
	if err != nil {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: err}
	}
	audit.Emit(ctx, s.Audit, audit.Event{
		Action:  auditAction,
		Actor:   audit.UUID(record.UUID),
		Object:  audit.Ref("session", sessionID),
		Outcome: audit.Succeeded,
	})
	return signin.Result{
		Decision:         signin.Authenticated,
		Email:            record.Email,
		UID:              record.UID,
		AccountID:        record.UUID,
		SessionID:        sessionID,
		Bearer:           bearer,
		Token:            rawToken,
		ExpiresAt:        expiresAt,
		RefreshToken:     refreshToken,
		RefreshExpiresAt: refreshExpiresAt,
		Factor:           factor,
	}
}

// CancelDeactivation restores a deactivating account within its cooling-off period using credentials
// and issues a fresh session.
func (s *Accounts) CancelDeactivation(ctx context.Context, in signin.CancelDeactivationInput) signin.Result {
	bearer, validDelivery := api.ResolveTokenDelivery(in.TokenDelivery, in.ClientPlatform)
	if !validDelivery {
		return signin.Result{Decision: signin.InvalidInput}
	}
	target := strings.TrimSpace(in.Identifier)
	if target == "" {
		target = strings.TrimSpace(in.Email)
	}
	if target == "" || in.Password == "" {
		return signin.Result{Decision: signin.InvalidInput}
	}
	if len(in.Password) > credentials.MaxPasswordBytes {
		return signin.Result{Decision: signin.PasswordTooLong}
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Login) {
		return signin.Result{Decision: signin.OriginDenied}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Login, admission.Subject{})
	if !allowed {
		return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: retryAfter}
	}
	defer release()

	record, found, invalid, err := s.resolveAccountByIdentifier(ctx, target)
	if invalid {
		return signin.Result{Decision: signin.InvalidInput}
	}
	if err != nil {
		return signin.Result{Decision: signin.AccountReadFailed, Cause: err}
	}
	if !found || record.IsAnonymized() || record.Password == "" {
		if err := s.Passwords.DummyCompare(ctx, in.Password); errors.Is(err, credentials.ErrPasswordBusy) {
			return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: 1, Cause: err}
		}
		return signin.Result{Decision: signin.AccountMissing, Email: target}
	}
	if record.UUID == "" || record.UID == nil {
		return signin.Result{Decision: signin.CredentialsIncomplete}
	}
	if err := s.Passwords.Compare(ctx, record.Password, in.Password); err != nil {
		if fault.Is(err, credentials.ErrPasswordMismatch) {
			return signin.Result{Decision: signin.PasswordMismatch, Email: record.Email}
		}
		if errors.Is(err, credentials.ErrPasswordBusy) {
			return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: 1, Cause: err}
		}
		return signin.Result{Decision: signin.PasswordCheckFailed, Cause: err}
	}
	now := clock.Now(s.Clock).UnixMilli()
	if record.IsMemorialized() {
		return signin.Result{Decision: signin.AccountMemorialized, Email: record.Email}
	}
	if record.IsBanned(now) {
		return signin.Result{Decision: signin.AccountBanned, BannedUntil: record.BannedUntil, Email: record.Email}
	}
	if !record.IsDeactivating() || record.ScheduledDeletionAt == nil || *record.ScheduledDeletionAt <= now {
		return signin.Result{Decision: signin.NotDeactivating, Email: record.Email}
	}
	canceled, cancelErr := s.cancelDeactivationOnLogin(ctx, record.UUID, now)
	if cancelErr != nil {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: cancelErr}
	}
	if !canceled {
		return signin.Result{Decision: signin.NotDeactivating, Email: record.Email}
	}
	meta := normalizeSessionMeta(in.SessionMeta, in.UserAgent, in.DeviceFingerprint)
	sessionID, rawToken, expiresAt, refreshToken, refreshExpiresAt, err := s.issueDualModeSessionAndAlerts(ctx, record, meta, in.Locale, now, bearer)
	if err != nil {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: err}
	}
	return signin.Result{
		Decision:         signin.Authenticated,
		Email:            record.Email,
		UID:              record.UID,
		AccountID:        record.UUID,
		SessionID:        sessionID,
		Bearer:           bearer,
		Token:            rawToken,
		ExpiresAt:        expiresAt,
		RefreshToken:     refreshToken,
		RefreshExpiresAt: refreshExpiresAt,
		Factor:           "none",
	}
}

// RefreshSession atomically rotates an active unconsumed 90-day refresh token into a fresh
// 30-minute non-elevated Bearer accessToken and 90-day refreshToken, revoking the entire
// token family immediately if a consumed refresh token is replayed.
func (s *Accounts) RefreshSession(ctx context.Context, in signin.RefreshInput) signin.Result {
	rawRefresh := strings.TrimSpace(in.RefreshToken)
	if rawRefresh == "" {
		return signin.Result{Decision: signin.InvalidInput}
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Login) {
		return signin.Result{Decision: signin.OriginDenied}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Login, admission.Subject{})
	if !allowed {
		return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: retryAfter}
	}
	defer release()

	rtStore, ok := s.Store.(api.RefreshTokenStore)
	if !ok {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: errors.New("refresh token store unavailable")}
	}
	newAccess, err := credentials.NewOpaqueToken()
	if err != nil {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: err}
	}
	newRefresh, err := credentials.NewOpaqueToken()
	if err != nil {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: err}
	}
	now := clock.Now(s.Clock).UnixMilli()
	accessExp := now + api.BearerAccessTokenTTL.Milliseconds()
	refreshExp := now + api.RefreshTokenTTL.Milliseconds()
	meta := normalizeSessionMeta(in.SessionMeta, in.UserAgent, in.DeviceFingerprint)
	meta.SessionKind = ""

	rot, err := rtStore.RotateRefreshToken(ctx, rawRefresh, newAccess, newRefresh, meta, now, accessExp, refreshExp)
	if err != nil {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: err}
	}
	switch rot.Status {
	case api.RefreshRotated:
		audit.Emit(ctx, s.Audit, audit.Event{
			Action:  audit.Define("accounts.session.refresh"),
			Actor:   audit.UUID(rot.AccountID),
			Object:  audit.Ref("session", rot.SessionID),
			Outcome: audit.Succeeded,
		})
		uid := rot.UID
		return signin.Result{
			Decision:         signin.Authenticated,
			UID:              &uid,
			AccountID:        rot.AccountID,
			SessionID:        rot.SessionID,
			Bearer:           true,
			Token:            rot.AccessToken,
			ExpiresAt:        rot.ExpiresAt,
			RefreshToken:     rot.RefreshToken,
			RefreshExpiresAt: rot.RefreshExpiresAt,
		}
	case api.RefreshReplayRevoked:
		audit.Emit(ctx, s.Audit, audit.Event{
			Action:  audit.Define("accounts.refresh_token.replay_revoked"),
			Actor:   audit.UUID(rot.AccountID),
			Object:  audit.Ref("session", rot.SessionID),
			Outcome: audit.Denied,
		})
		return signin.Result{Decision: signin.InvalidRefreshToken}
	case api.RefreshAccountBanned:
		return signin.Result{Decision: signin.AccountBanned, BannedUntil: rot.BannedUntil}
	case api.RefreshAccountMemorialized:
		return signin.Result{Decision: signin.AccountMemorialized}
	case api.RefreshAccountDeactivating:
		return signin.Result{Decision: signin.AccountDeactivating, ScheduledDeletionAt: rot.ScheduledDeletionAt}
	default:
		return signin.Result{Decision: signin.InvalidRefreshToken}
	}
}

// ElevateSession re-verifies credentials (or TOTP/email verification proof for passwordless
// accounts) for an authenticated account and mints a dedicated short-lived elevated Bearer
// session without altering browser cookies.
func (s *Accounts) ElevateSession(ctx context.Context, in signin.ElevateInput) signin.Result {
	accountID := strings.TrimSpace(in.AccountID)
	if accountID == "" {
		return signin.Result{Decision: signin.InvalidInput}
	}
	if len(in.Password) > credentials.MaxPasswordBytes {
		return signin.Result{Decision: signin.PasswordTooLong}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Credentials, admission.VerifiedUUID(accountID))
	if !allowed {
		return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: retryAfter}
	}
	defer release()

	record, err := s.Store.ByAccountID(ctx, accountID)
	if api.IsMissing(err) || record.IsAnonymized() {
		if in.Password != "" && s.Passwords != nil {
			if busyErr := s.Passwords.DummyCompare(ctx, in.Password); errors.Is(busyErr, credentials.ErrPasswordBusy) {
				return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: 1, Cause: busyErr}
			}
		}
		return signin.Result{Decision: signin.AccountMissing}
	}
	if err != nil {
		return signin.Result{Decision: signin.AccountReadFailed, Cause: err}
	}
	if record.UUID == "" || record.UID == nil {
		return signin.Result{Decision: signin.CredentialsIncomplete}
	}
	now := clock.Now(s.Clock).UnixMilli()
	if record.IsMemorialized() {
		return signin.Result{Decision: signin.AccountMemorialized, Email: record.Email}
	}
	if record.IsBanned(now) {
		return signin.Result{Decision: signin.AccountBanned, BannedUntil: record.BannedUntil, Email: record.Email}
	}
	if record.IsDeactivating() {
		return signin.Result{
			Decision:            signin.AccountDeactivating,
			ScheduledDeletionAt: record.ScheduledDeletionAt,
			Email:               record.Email,
		}
	}

	factor := "none"
	if record.Password != "" {
		if in.Password == "" {
			return signin.Result{Decision: signin.InvalidInput}
		}
		if s.Passwords == nil {
			return signin.Result{Decision: signin.PasswordCheckFailed}
		}
		if err := s.Passwords.Compare(ctx, record.Password, in.Password); err != nil {
			if fault.Is(err, credentials.ErrPasswordMismatch) {
				audit.Emit(ctx, s.Audit, audit.Event{
					Action:  audit.Define("accounts.session.elevate"),
					Actor:   audit.UUID(record.UUID),
					Object:  audit.Ref("account", record.UUID),
					Outcome: audit.Denied,
				})
				return signin.Result{Decision: signin.PasswordMismatch, Email: record.Email}
			}
			if errors.Is(err, credentials.ErrPasswordBusy) {
				return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: 1, Cause: err}
			}
			return signin.Result{Decision: signin.PasswordCheckFailed, Cause: err}
		}
		switch record.Factor {
		case "totp":
			factor = "totp"
			if in.OTP == "" {
				return signin.Result{Decision: signin.TOTPRequired, Factor: factor}
			}
			if s.Proofs == nil {
				return signin.Result{Decision: signin.SessionCreateFailed}
			}
			if err = s.Proofs.VerifyLoginTOTP(ctx, record.UUID, record.Token, in.OTP); err != nil {
				audit.Emit(ctx, s.Audit, audit.Event{
					Action:  audit.Define("accounts.session.elevate"),
					Actor:   audit.UUID(record.UUID),
					Object:  audit.Ref("account", record.UUID),
					Outcome: audit.Denied,
				})
				return signin.Result{Decision: signin.TOTPFailed, Factor: factor, Cause: err}
			}
		case "email":
			factor = "email"
			if in.Code == "" {
				return signin.Result{Decision: signin.EmailCodeRequired, Factor: factor}
			}
			if len(in.Code) != 6 {
				return signin.Result{Decision: signin.EmailCodeMalformed, Factor: factor}
			}
			if s.Proofs == nil {
				return signin.Result{Decision: signin.SessionCreateFailed}
			}
			if err = s.Proofs.VerifyEmail(ctx, record.EmailLower, in.Code, "login"); err != nil {
				audit.Emit(ctx, s.Audit, audit.Event{
					Action:  audit.Define("accounts.session.elevate"),
					Actor:   audit.UUID(record.UUID),
					Object:  audit.Ref("account", record.UUID),
					Outcome: audit.Denied,
				})
				return signin.Result{Decision: signin.EmailProofFailed, Factor: factor, Cause: err}
			}
		}
	} else {
		// Passwordless account (e.g. Passkey-only or Magic-Link-only): verify supplied TOTP or
		// email login verification code, or guide caller to Passkey / verification-code step-up.
		switch {
		case (record.Factor == "totp" || record.Token != "") && in.OTP != "":
			factor = "totp"
			if s.Proofs == nil {
				return signin.Result{Decision: signin.SessionCreateFailed}
			}
			if err = s.Proofs.VerifyLoginTOTP(ctx, record.UUID, record.Token, in.OTP); err != nil {
				audit.Emit(ctx, s.Audit, audit.Event{
					Action:  audit.Define("accounts.session.elevate"),
					Actor:   audit.UUID(record.UUID),
					Object:  audit.Ref("account", record.UUID),
					Outcome: audit.Denied,
				})
				return signin.Result{Decision: signin.TOTPFailed, Factor: factor, Cause: err}
			}
		case record.EmailLower != "" && in.Code != "":
			factor = "email"
			if len(in.Code) != 6 {
				return signin.Result{Decision: signin.EmailCodeMalformed, Factor: factor}
			}
			if s.Proofs == nil {
				return signin.Result{Decision: signin.SessionCreateFailed}
			}
			if err = s.Proofs.VerifyEmail(ctx, record.EmailLower, in.Code, "login"); err != nil {
				audit.Emit(ctx, s.Audit, audit.Event{
					Action:  audit.Define("accounts.session.elevate"),
					Actor:   audit.UUID(record.UUID),
					Object:  audit.Ref("account", record.UUID),
					Outcome: audit.Denied,
				})
				return signin.Result{Decision: signin.EmailProofFailed, Factor: factor, Cause: err}
			}
		case record.Factor == "totp":
			return signin.Result{Decision: signin.TOTPRequired, Factor: "totp"}
		case record.Factor == "email":
			return signin.Result{Decision: signin.EmailCodeRequired, Factor: "email"}
		default:
			return signin.Result{Decision: signin.PasswordlessStepUpRequired, Email: record.Email}
		}
	}

	rawToken, err := credentials.NewOpaqueToken()
	if err != nil {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: err}
	}
	expiresAt := now + ElevatedSessionTTL.Milliseconds()
	meta := normalizeSessionMeta(in.SessionMeta, in.UserAgent, in.DeviceFingerprint)
	meta.SessionKind = api.SessionKindElevated
	var sessionID string
	if secStore, hasSec := s.Store.(api.SessionSecurityStore); hasSec {
		sessionID, err = secStore.CreateSessionWithMeta(ctx, record.UUID, *record.UID, rawToken, meta, now, expiresAt)
	} else {
		sessionID, err = s.Store.CreateSession(ctx, record.UUID, *record.UID, rawToken, meta.UserAgent, now, expiresAt)
	}
	if err != nil {
		audit.Emit(ctx, s.Audit, audit.Event{
			Action:  audit.Define("accounts.session.elevate"),
			Actor:   audit.UUID(record.UUID),
			Object:  audit.Ref("account", record.UUID),
			Outcome: audit.WriteFailure(err),
		})
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: err}
	}
	audit.Emit(ctx, s.Audit, audit.Event{
		Action:  audit.Define("accounts.session.elevate"),
		Actor:   audit.UUID(record.UUID),
		Object:  audit.Ref("session", sessionID),
		Outcome: audit.Succeeded,
	})
	return signin.Result{
		Decision:  signin.Authenticated,
		Email:     record.Email,
		UID:       record.UID,
		AccountID: record.UUID,
		SessionID: sessionID,
		Token:     rawToken,
		ExpiresAt: expiresAt,
		Factor:    factor,
	}
}
