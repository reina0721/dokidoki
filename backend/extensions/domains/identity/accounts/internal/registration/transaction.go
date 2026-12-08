package registration

import (
	"context"
	"errors"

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

type registrationRollbackStore interface {
	RollbackRegistration(ctx context.Context, accountID string) error
}

// Persist executes registration as a cross-domain compensating saga:
//  1. Atomically allocate UID, consume optional quiz pass, and insert account+session in accounts' store.
//  2. Atomically claim invitation code in invitations' own store (compensating Step 1 on failure).
//  3. Seed initial profile+settings in profiles' own store (compensating Steps 2 and 1 on failure).
func (s *Accounts) Persist(ctx context.Context, record api.Credentials, name string, nickname *string, code, userAgent string, expiresAt int64) (int64, string, error) {
	return s.persistWithPolicy(ctx, record, name, nickname, api.RegistrationModeInviteOnly, code, "", api.SessionMeta{UserAgent: userAgent}, expiresAt)
}

func (s *Accounts) persistWithPolicy(ctx context.Context, record api.Credentials, name string, nickname *string, mode, inviteCode, quizPassHash string, meta api.SessionMeta, expiresAt int64) (int64, string, error) {
	var (
		uid       int64
		sessionID string
	)
	// Step 1: Single-leaf atomic commit inside accounts' own routed database.
	txRunner := s.Tx
	if txRunner == nil {
		if t, ok := s.Store.(transaction.Transactor); ok {
			txRunner = t
		}
	}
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
		var sid string
		if secStore, ok := s.Store.(api.SessionSecurityStore); ok {
			sid, err = secStore.CreateSessionWithMeta(tx, record.UUID, uid, record.Token, meta, record.Created, expiresAt)
		} else {
			sid, err = s.Store.CreateSession(tx, record.UUID, uid, record.Token, meta.UserAgent, record.Created, expiresAt)
		}
		if err != nil {
			return err
		}
		sessionID = sid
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

	compensateAccount := func() {
		if rb, ok := s.Store.(registrationRollbackStore); ok {
			_ = rb.RollbackRegistration(ctx, record.UUID)
		}
	}

	// Step 2: Claim invitation in invitations' own store (decoupled from accounts' transaction).
	invitationClaimed := false
	if mode != api.RegistrationModeOpen && mode != api.RegistrationModeQuizPass {
		ok, claimErr := s.Invitations.Claim(ctx, inviteCode, uid, record.UUID, record.Created)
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

	// Step 3: Seed initial profile + settings in profiles' own store.
	if seedErr := s.Profiles.Seed(ctx, record.UUID, uid, name, nickname, record.Created); seedErr != nil {
		if invitationClaimed {
			if rel, ok := s.Invitations.(claimReleaser); ok {
				_ = rel.ReleaseClaim(ctx, inviteCode, record.UUID)
			}
		}
		compensateAccount()
		return 0, "", seedErr
	}
	return uid, sessionID, nil
}
