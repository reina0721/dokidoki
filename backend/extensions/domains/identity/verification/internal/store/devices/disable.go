package devices

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

func (s *Devices) DisableTOTP(ctx context.Context, a store.FactorAccount, token string, p store.VerifiedTOTP, clock func() time.Time) error {
	// Step 1: Atomically verify credentials and disable factor in accounts' own store
	// (outside verification's local transaction to maintain single-owner tx isolation).
	if err := s.Accounts.DisableFactor(ctx, a.UUID, token, a.Password, a.Type, clock().UnixMilli()); err != nil {
		return err
	}
	// Step 2: Atomically clean up TOTP device in verification's own store.
	return s.Store.WithinTx(ctx, func(tx context.Context) error {
		if p.BackupHash != "" {
			if err := s.ResetTOTP(tx, p, clock().UnixMilli()); err != nil {
				return err
			}
		}
		return s.removeTOTP(tx, p.Device)
	})
}

func (s *Devices) DisableEmail(ctx context.Context, a store.FactorAccount, token string, challenge store.EmailChallenge, clock func() time.Time) error {
	if err := s.Challenges.ConsumeEmail(ctx, true, challenge); err != nil {
		return err
	}
	return s.Accounts.DisableFactor(ctx, a.UUID, token, a.Password, a.Type, clock().UnixMilli())
}

// ForceDisableFactor removes any active 2FA factor (TOTP or Email) on behalf of an elevated administrator
// and scrubs persisted TOTP authenticator documents for the target account.
func (s *Devices) ForceDisableFactor(ctx context.Context, a store.FactorAccount, now int64) error {
	if a.Type == "totp" || a.Type == "email" {
		if err := s.Accounts.DisableFactor(ctx, a.UUID, "", a.Password, a.Type, now); err != nil {
			return err
		}
	}
	_, err := s.collection().DeleteMany(ctx, datastore.Eq("UUID", a.UUID))
	return err
}
