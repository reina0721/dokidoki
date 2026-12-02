package registration

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

var ErrInvitationUnavailable = errors.New("invitation unavailable")

// Persist executes the five dependent writes using the driver's current transaction context.
func (s *Accounts) Persist(ctx context.Context, record api.Credentials, name string, nickname *string, code string) (int64, error) {
	var uid int64
	err := s.Tx.Within(ctx, func(tx context.Context) error {
		next, err := s.Store.NextUID(tx)
		if err != nil {
			return err
		}
		uid = next
		ok, err := s.Invitations.Claim(tx, code, uid, record.UUID, record.Created)
		if err != nil {
			return err
		}
		if !ok {
			return ErrInvitationUnavailable
		}
		record.UID = &uid
		if err = s.Store.InsertAccount(tx, record); err != nil {
			return err
		}
		return s.Profiles.Seed(tx, record.UUID, uid, name, nickname, record.Created)
	})
	return uid, err
}
