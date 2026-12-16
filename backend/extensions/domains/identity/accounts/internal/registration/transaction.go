package registration

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

var (
	ErrInvitationUnavailable = errors.New("invitation unavailable")
	ErrQuizPassUnavailable   = errors.New("entrance quiz pass unavailable")
)

type claimReleaser interface {
	ReleaseClaim(ctx context.Context, code, assigneeUUID string) error
}

type profileSeedRollbacker interface {
	RollbackSeed(ctx context.Context, uuid string, uid int64) error
}

type registrationRollbackStore interface {
	RollbackRegistration(ctx context.Context, accountID string) error
}

type registrationBootstrapStore interface {
	FinalizeRegistration(ctx context.Context, accountID string) error
	FindStaleBootstrapByEmail(ctx context.Context, email string, nowMillis int64) (accountID string, uid int64, inviteCode string, found bool, err error)
}

const bootstrapHintPrefix = "bootstrap:"

func (s *Accounts) reapStaleBootstrapForEmail(ctx context.Context, email string, nowMillis int64) {
	bs, ok := s.Store.(registrationBootstrapStore)
	if !ok || strings.TrimSpace(email) == "" {
		return
	}
	uncanceled := context.WithoutCancel(ctx)
	accountID, uid, inviteCode, found, err := bs.FindStaleBootstrapByEmail(uncanceled, email, nowMillis)
	if err != nil || !found || accountID == "" {
		return
	}
	if rs, ok := s.Profiles.(profileSeedRollbacker); ok {
		_ = rs.RollbackSeed(uncanceled, accountID, uid)
	}
	if inviteCode != "" && s.Invitations != nil {
		if rel, ok := s.Invitations.(claimReleaser); ok {
			_ = rel.ReleaseClaim(uncanceled, inviteCode, accountID)
		}
	}
	if rb, ok := s.Store.(registrationRollbackStore); ok {
		_ = rb.RollbackRegistration(uncanceled, accountID)
	}
}

// Persist executes registration as a crash-resilient, two-phase single-leaf saga:
//  1. Atomically allocate UID, consume optional quiz pass, and insert a provisional bootstrap
//     account (with no active session yet) in accounts' own store.
//  2. Atomically claim invitation code in invitations' own store (compensating Step 1 on failure).
//  3. Atomically seed initial profile+settings in profiles' own store (compensating Steps 2 and 1 on failure).
//  4. Atomically clear the provisional bootstrap marker and issue the initial user session in accounts' store.
func (s *Accounts) Persist(ctx context.Context, record api.Credentials, name string, nickname *string, code, userAgent string, expiresAt int64) (int64, string, error) {
	return s.persistWithPolicy(ctx, record, name, nickname, api.RegistrationModeInviteOnly, code, "", api.SessionMeta{UserAgent: userAgent}, expiresAt)
}

func (s *Accounts) persistWithPolicy(ctx context.Context, record api.Credentials, name string, nickname *string, mode, inviteCode, quizPassHash string, meta api.SessionMeta, expiresAt int64) (int64, string, error) {
	return s.persistWithPolicyAndDelivery(ctx, record, name, nickname, mode, inviteCode, quizPassHash, meta, expiresAt, "", 0)
}

func (s *Accounts) createInitialRegistrationSession(tx context.Context, accountID string, uid int64, rawToken string, meta api.SessionMeta, now, expiresAt int64, rawRefreshToken string, refreshExpiresAt int64) (string, error) {
	if rawRefreshToken != "" {
		rtStore, ok := s.Store.(api.RefreshTokenStore)
		if !ok {
			return "", errors.New("refresh token store unavailable")
		}
		sid, _, err := rtStore.CreateBearerSessionWithMeta(tx, accountID, uid, rawToken, rawRefreshToken, meta, now, expiresAt, refreshExpiresAt)
		return sid, err
	}
	if secStore, ok := s.Store.(api.SessionSecurityStore); ok {
		return secStore.CreateSessionWithMeta(tx, accountID, uid, rawToken, meta, now, expiresAt)
	}
	return s.Store.CreateSession(tx, accountID, uid, rawToken, meta.UserAgent, now, expiresAt)
}

func (s *Accounts) persistWithPolicyAndDelivery(ctx context.Context, record api.Credentials, name string, nickname *string, mode, inviteCode, quizPassHash string, meta api.SessionMeta, expiresAt int64, rawRefreshToken string, refreshExpiresAt int64) (int64, string, error) {
	if record.Email != "" {
		s.reapStaleBootstrapForEmail(ctx, record.Email, record.Created)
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
	bs, twoPhaseBootstrap := s.Store.(registrationBootstrapStore)
	if twoPhaseBootstrap && record.Hint == "" {
		record.Hint = bootstrapHintPrefix + inviteCode
	}

	// Step 1: Single-leaf atomic provisional commit inside accounts' own routed database.
	runStep1 := func(tx context.Context) error {
		next, err := s.Store.NextUID(tx)
		if err != nil {
			return err
		}
		uid = next
		if mode == api.RegistrationModeQuizPass {
			policyStore, ok := s.Store.(api.RegistrationPolicyStore)
			if !ok {
				return ErrQuizPassUnavailable
			}
			consumed, err := policyStore.ConsumeQuizPass(tx, quizPassHash, record.Created)
			if err != nil {
				return err
			}
			if !consumed {
				return ErrQuizPassUnavailable
			}
		}
		record.UID = &uid
		if err = s.Store.InsertAccount(tx, record); err != nil {
			return err
		}
		if !twoPhaseBootstrap {
			sid, sErr := s.createInitialRegistrationSession(tx, record.UUID, uid, record.Token, meta, record.Created, expiresAt, rawRefreshToken, refreshExpiresAt)
			if sErr != nil {
				return sErr
			}
			sessionID = sid
		}
		return nil
	}
	var err error
	if txRunner != nil {
		err = txRunner.Within(ctx, runStep1)
	} else {
		err = runStep1(ctx)
	}
	if err != nil {
		return 0, "", err
	}

	uncanceled := context.WithoutCancel(ctx)
	compensateAccount := func() {
		if rb, ok := s.Store.(registrationRollbackStore); ok {
			_ = rb.RollbackRegistration(uncanceled, record.UUID)
		}
	}

	// Step 2: Claim invitation in invitations' own store (decoupled from accounts' transaction).
	invitationClaimed := false
	if mode != api.RegistrationModeOpen && mode != api.RegistrationModeQuizPass {
		ok, claimErr := s.Invitations.Claim(uncanceled, inviteCode, uid, record.UUID, record.Created)
		if claimErr != nil {
			compensateAccount()
			return 0, "", claimErr
		}
		if !ok {
			compensateAccount()
			return 0, "", ErrInvitationUnavailable
		}
		invitationClaimed = true
	}

	// Step 3: Seed initial profile + settings atomically in profiles' own store.
	if seedErr := s.Profiles.Seed(uncanceled, record.UUID, uid, name, nickname, record.Created); seedErr != nil {
		if invitationClaimed {
			if rel, ok := s.Invitations.(claimReleaser); ok {
				_ = rel.ReleaseClaim(uncanceled, inviteCode, record.UUID)
			}
		}
		compensateAccount()
		return 0, "", seedErr
	}

	// Step 4: Finalize provisional bootstrap account and issue live session atomically.
	if twoPhaseBootstrap {
		runStep4 := func(tx context.Context) error {
			if fErr := bs.FinalizeRegistration(tx, record.UUID); fErr != nil {
				return fErr
			}
			sid, sErr := s.createInitialRegistrationSession(tx, record.UUID, uid, record.Token, meta, record.Created, expiresAt, rawRefreshToken, refreshExpiresAt)
			if sErr != nil {
				return sErr
			}
			sessionID = sid
			return nil
		}
		var finErr error
		if txRunner != nil {
			finErr = txRunner.Within(uncanceled, runStep4)
		} else {
			finErr = runStep4(uncanceled)
		}
		if finErr != nil {
			if rs, ok := s.Profiles.(profileSeedRollbacker); ok {
				_ = rs.RollbackSeed(uncanceled, record.UUID, uid)
			}
			if invitationClaimed {
				if rel, ok := s.Invitations.(claimReleaser); ok {
					_ = rel.ReleaseClaim(uncanceled, inviteCode, record.UUID)
				}
			}
			compensateAccount()
			return 0, "", finErr
		}
	}
	return uid, sessionID, nil
}
