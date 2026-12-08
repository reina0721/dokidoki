package devices

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

func (s *Devices) ResetTOTP(ctx context.Context, p store.VerifiedTOTP, now int64) error {
	conds := []datastore.Filter{
		datastore.Eq("_id", p.Device.ID),
		datastore.Eq("enabled", p.Device.Enabled),
	}
	mut := datastore.NewMutation().Set("attempts", 0).Set("editDateTime", now)
	if p.BackupHash != "" {
		conds = append(conds, datastore.Eq("backupCodeHash", p.BackupHash))
		mut = mut.Pull("backupCodeHash", p.BackupHash)
	}
	return store.Matched(s.collection().UpdateOne(ctx, datastore.And(conds...), mut, false))
}

func (s *Devices) removeTOTP(ctx context.Context, device store.TOTPDevice) error {
	deleted, err := s.collection().DeleteOne(ctx, datastore.And(datastore.Eq("_id", device.ID), datastore.Eq("enabled", true)))
	if err != nil {
		return err
	}
	if deleted != 1 {
		return datastore.ErrNotFound
	}
	return nil
}

func (s *Devices) CompleteTOTPLogin(ctx context.Context, uuid, token string, p store.VerifiedTOTP, clock func() time.Time) error {
	// Step 1: Verify session and record login (or recovery disable) in accounts' own store.
	if err := s.Accounts.FinishTOTPLogin(ctx, uuid, token, p.Recovery, clock().UnixMilli()); err != nil {
		return err
	}
	// Step 2: Remove device on recovery or reset attempts / consume backup code.
	if p.Recovery {
		return s.removeTOTP(ctx, p.Device)
	}
	return s.ResetTOTP(ctx, p, clock().UnixMilli())
}
