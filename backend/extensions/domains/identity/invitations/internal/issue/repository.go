package issue

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
)

type Issuer interface {
	LockIssuer(context.Context, int64, string) (string, int64, func() error, error)
}
type Repository struct {
	api.Records
	Transactions transaction.Transactor
	Issuer       Issuer
}

func (s *Repository) CreateInvitation(ctx context.Context, uid int64, token, code string, at int64, allowed func() bool) (api.Invitation, error) {
	var invite api.Invitation
	err := s.Transactions.Within(ctx, func(tx context.Context) error {
		owner, created, restore, err := s.Issuer.LockIssuer(tx, uid, token)
		if err != nil {
			if fault.Is(err, transaction.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if allowed != nil && !allowed() {
			return api.ErrOriginDenied
		}
		cutoff := at - (7 * 24 * time.Hour).Milliseconds()
		if created > cutoff {
			return api.ErrNewAccountCooldown
		}
		recent, err := s.IssuedSince(tx, uid, cutoff)
		if err != nil {
			return err
		}
		if recent {
			return api.ErrInvitationCooldown
		}
		invite = api.Invitation{CreatorUID: uid, CreatorUUID: owner, Code: code, Generated: at, Edited: at, Created: at}
		if err := s.InsertInvitation(tx, invite); err != nil {
			return err
		}
		return restore()
	})
	return invite, err
}

type Claims struct {
	Records  api.Records
	Boundary transaction.Boundary
}

func (s Claims) Available(ctx context.Context, code string) (bool, error) {
	if !api.ValidCode(code) {
		return false, nil
	}
	inv, err := s.Records.Invitation(ctx, code)
	if errors.Is(err, api.ErrNotFound) {
		return false, nil
	}
	return err == nil && !inv.Disabled && inv.Assignee == nil, err
}
func (s Claims) Claim(ctx context.Context, code string, uid int64, uuid string, at int64) (bool, error) {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return false, err
	}
	return s.Records.Claim(ctx, code, uid, uuid, at)
}
