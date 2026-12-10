package registration

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

const minSetupPasswordBytes = 8

var ErrSetupAlreadyInitialized = errors.New("instance already initialized")

type setupAccountProbe interface {
	HasAnyAccount(context.Context) (bool, error)
}

// SetupStatus reports whether at least one user account has already been initialized.
func (s *Accounts) SetupStatus(ctx context.Context) (bool, error) {
	probe, ok := s.Store.(setupAccountProbe)
	if !ok {
		return false, errors.New("setup status probe unavailable")
	}
	return probe.HasAnyAccount(ctx)
}

// InitializeAdmin atomically bootstraps the initial super_admin account on a brand-new
// zero-config database. Once any account exists in user-auths, it permanently refuses
// further setup attempts with api.SetupAlreadyInitialized.
func (s *Accounts) InitializeAdmin(ctx context.Context, in api.SetupInput) api.RegistrationResult {
	event := audit.Event{Action: audit.Define("accounts.setup.initialize")}
	fail := func(state api.RegistrationState, cause error) api.RegistrationResult {
		disposition := fault.Rejected
		if cause != nil {
			disposition = fault.Classify(cause)
		}
		if disposition == fault.Rejected {
			event.Outcome = audit.Denied
		} else if event.Outcome == "" {
			event.Outcome = audit.Failed
		}
		audit.Emit(ctx, s.Audit, event)
		return api.RegistrationResult{State: state, Cause: cause, Disposition: disposition}
	}

	probe, ok := s.Store.(setupAccountProbe)
	if !ok {
		return fail(api.RegistrationPersistFailed, errors.New("setup status probe unavailable"))
	}

	email := strings.TrimSpace(in.Email)
	name := s.Profiles.NormalizeUsername(in.Username)
	if !identifier.Email.MatchString(email) || len(in.Password) < minSetupPasswordBytes || name == "" {
		return fail(api.RegistrationInvalid, nil)
	}
	if len(in.Password) > credentials.MaxPasswordBytes {
		return fail(api.RegistrationPasswordTooLong, nil)
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Register) {
		return fail(api.RegistrationOriginDenied, nil)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Register, admission.Subject{})
	if !allowed {
		res := fail(api.RegistrationBusy, nil)
		res.RetryAfterSeconds = retryAfter
		return res
	}
	defer release()

	// Fast pre-check prior to Argon2id hashing.
	initialized, err := probe.HasAnyAccount(ctx)
	if err != nil {
		return fail(api.RegistrationEmailCheckFailed, err)
	}
	if initialized {
		return fail(api.SetupAlreadyInitialized, nil)
	}

	passwords, releaseHash, err := s.Passwords.ReserveHash(ctx)
	if err != nil {
		return fail(api.HashReservationFailed, err)
	}
	defer releaseHash()

	hash, err := passwords.Hash(ctx, in.Password)
	if err != nil {
		return fail(api.RegistrationHashFailed, err)
	}

	now := clock.Now(s.Clock).UnixMilli()
	accountID, err := identifier.NewAccountID()
	if err != nil {
		return fail(api.AccountIDFailed, err)
	}
	rawToken, err := credentials.NewOpaqueToken()
	if err != nil {
		return fail(api.SessionCredentialsFailed, err)
	}
	expiresAt := now + defaultSessionTTL.Milliseconds()
	record := api.Credentials{
		UUID:            accountID,
		Email:           email,
		EmailLower:      strings.ToLower(email),
		Password:        hash,
		Token:           rawToken,
		Roles:           []string{"super_admin", "admin", "user"},
		Factor:          "none",
		Created:         now,
		Edited:          now,
		PasswordUpdated: now,
	}
	event.Object = audit.Ref("account", record.UUID)
	meta := in.SessionMeta
	if meta.UserAgent == "" {
		meta.UserAgent = in.UserAgent
	}

	var (
		uid       int64
		sessionID string
	)
	txRunner := s.Tx
	if txRunner == nil {
		if t, ok := s.Store.(transaction.Transactor); ok {
			txRunner = t
		}
	}
	runStep1 := func(tx context.Context) error {
		// Re-check inside single-leaf transaction to make concurrent bootstrap race-safe.
		already, checkErr := probe.HasAnyAccount(tx)
		if checkErr != nil {
			return checkErr
		}
		if already {
			return ErrSetupAlreadyInitialized
		}
		next, uidErr := s.Store.NextUID(tx)
		if uidErr != nil {
			return uidErr
		}
		uid = next
		record.UID = &uid
		if insertErr := s.Store.InsertAccount(tx, record); insertErr != nil {
			return insertErr
		}
		var sid string
		var sessErr error
		if secStore, ok := s.Store.(api.SessionSecurityStore); ok {
			sid, sessErr = secStore.CreateSessionWithMeta(tx, record.UUID, uid, record.Token, meta, record.Created, expiresAt)
		} else {
			sid, sessErr = s.Store.CreateSession(tx, record.UUID, uid, record.Token, meta.UserAgent, record.Created, expiresAt)
		}
		if sessErr != nil {
			return sessErr
		}
		sessionID = sid
		return nil
	}
	if txRunner != nil {
		err = txRunner.Within(ctx, runStep1)
	} else {
		err = runStep1(ctx)
	}
	if errors.Is(err, ErrSetupAlreadyInitialized) {
		return fail(api.SetupAlreadyInitialized, nil)
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		return fail(api.RegistrationPersistFailed, err)
	}

	if seedErr := s.Profiles.Seed(ctx, record.UUID, uid, name, in.Nickname, record.Created); seedErr != nil {
		if rb, ok := s.Store.(registrationRollbackStore); ok {
			_ = rb.RollbackRegistration(ctx, record.UUID)
		}
		event.Outcome = audit.WriteFailure(seedErr)
		return fail(api.RegistrationPersistFailed, seedErr)
	}

	event.Actor = audit.UUID(record.UUID)
	event.Outcome = audit.Succeeded
	audit.Emit(ctx, s.Audit, event)
	return api.RegistrationResult{
		State:     api.AccountRegistered,
		UID:       &uid,
		AccountID: record.UUID,
		SessionID: sessionID,
		Token:     rawToken,
		ExpiresAt: expiresAt,
	}
}
