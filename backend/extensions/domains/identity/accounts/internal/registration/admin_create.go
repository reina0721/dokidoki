package registration

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

// AdminCreateAccount provisions a new user account directly on behalf of an elevated
// administrator (bypassing email verification codes, invitation gates, and entrance quizzes).
// Uses single-leaf account transaction followed by cross-leaf profile seeding with compensating rollback.
func (s *Accounts) AdminCreateAccount(ctx context.Context, actorAccountID string, in api.AdminCreateInput) api.RegistrationResult {
	event := audit.Event{
		Action:  audit.Define("accounts.admin.create"),
		Actor:   audit.UUID(actorAccountID),
		Outcome: audit.Unconfirmed,
	}
	fail := func(state api.RegistrationState, cause error) api.RegistrationResult {
		disposition := fault.Rejected
		if cause != nil {
			disposition = fault.Classify(cause)
		}
		if disposition == fault.Rejected {
			event.Outcome = audit.Denied
		} else if event.Outcome == "" || event.Outcome == audit.Unconfirmed {
			event.Outcome = audit.Failed
		}
		audit.Emit(ctx, s.Audit, event)
		return api.RegistrationResult{State: state, Cause: cause, Disposition: disposition}
	}

	email := strings.TrimSpace(in.Email)
	name := s.Profiles.NormalizeUsername(in.Username)
	if !identifier.Email.MatchString(email) || len(in.Password) < minSetupPasswordBytes || name == "" {
		return fail(api.RegistrationInvalid, nil)
	}
	if len(in.Password) > credentials.MaxPasswordBytes {
		return fail(api.RegistrationPasswordTooLong, nil)
	}

	roles := normalizeAdminRoles(in.Roles)
	if len(roles) == 0 {
		roles = []string{"user"}
	}

	now := clock.Now(s.Clock).UnixMilli()
	s.reapStaleBootstrapForEmail(ctx, email, now)

	exists, err := s.Store.EmailExists(ctx, email)
	if err != nil {
		return fail(api.RegistrationEmailCheckFailed, err)
	}
	if exists {
		return fail(api.RegistrationEmailTaken, nil)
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

	accountID, err := identifier.NewAccountID()
	if err != nil {
		return fail(api.AccountIDFailed, err)
	}
	rawToken, err := credentials.NewOpaqueToken()
	if err != nil {
		return fail(api.SessionCredentialsFailed, err)
	}

	record := api.Credentials{
		UUID:            accountID,
		Email:           email,
		EmailLower:      strings.ToLower(email),
		Password:        hash,
		Token:           rawToken,
		Hint:            "bootstrap:admin-create",
		Roles:           roles,
		Factor:          "none",
		Created:         now,
		Edited:          now,
		PasswordUpdated: now,
	}
	event.Object = audit.Ref("account", record.UUID)

	txRunner := s.Tx
	if txRunner == nil {
		if t, ok := s.Store.(transaction.Transactor); ok {
			txRunner = t
		}
	}
	bs, twoPhaseBootstrap := s.Store.(registrationBootstrapStore)
	if twoPhaseBootstrap && record.Hint == "" {
		record.Hint = bootstrapHintPrefix
	}
	var uid int64
	runStep1 := func(tx context.Context) error {
		next, uidErr := s.Store.NextUID(tx)
		if uidErr != nil {
			return uidErr
		}
		uid = next
		record.UID = &uid
		return s.Store.InsertAccount(tx, record)
	}
	if txRunner != nil {
		err = txRunner.Within(ctx, runStep1)
	} else {
		err = runStep1(ctx)
	}
	if err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return fail(api.RegistrationEmailTaken, nil)
		}
		event.Outcome = audit.WriteFailure(err)
		return fail(api.RegistrationPersistFailed, err)
	}

	if seedErr := s.Profiles.Seed(ctx, record.UUID, uid, name, in.Nickname, record.Created); seedErr != nil {
		if rb, ok := s.Store.(registrationRollbackStore); ok {
			_ = rb.RollbackRegistration(ctx, record.UUID)
		}
		if errors.Is(seedErr, datastore.ErrDuplicateKey) || strings.Contains(strings.ToLower(seedErr.Error()), "username") {
			return fail(api.RegistrationUsernameTaken, nil)
		}
		event.Outcome = audit.WriteFailure(seedErr)
		return fail(api.RegistrationPersistFailed, seedErr)
	}

	if twoPhaseBootstrap {
		finalize := func(tx context.Context) error {
			return bs.FinalizeRegistration(tx, record.UUID)
		}
		if txRunner != nil {
			err = txRunner.Within(ctx, finalize)
		} else {
			err = finalize(ctx)
		}
		if err != nil {
			event.Outcome = audit.WriteFailure(err)
			return fail(api.RegistrationPersistFailed, err)
		}
	}

	event.Outcome = audit.Succeeded
	audit.Emit(ctx, s.Audit, event)
	return api.RegistrationResult{
		State:     api.AccountRegistered,
		UID:       &uid,
		AccountID: record.UUID,
		ExpiresAt: record.Created,
	}
}

func normalizeAdminRoles(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		trimmed := strings.TrimSpace(r)
		if trimmed == "" || slices.Contains(out, trimmed) {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}
