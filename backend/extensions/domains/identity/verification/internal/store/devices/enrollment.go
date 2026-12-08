package devices

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/challenge"
)

type Devices struct {
	Store      datastore.Store
	Accounts   store.Accounts
	Challenges *challenge.Challenges
}

func (s *Devices) collection() datastore.Collection {
	return s.Store.Collection("user-totp-authenticators")
}

func singleFactorDocument[T any](ctx context.Context, c datastore.Collection, where datastore.Filter, projection []string) (T, error) {
	var zero T
	var found []T
	if err := c.Find(ctx, where, datastore.FindOptions{Projection: projection, Limit: 2}, &found); err != nil {
		return zero, err
	}
	if len(found) != 1 {
		return zero, datastore.ErrNotFound
	}
	return found[0], nil
}

func (s *Devices) ClaimTOTP(ctx context.Context, uuid string, pendingURI string, now time.Time, max int, lock time.Duration) (store.TOTPDevice, error) {
	conds := []datastore.Filter{
		datastore.Eq("UUID", uuid),
		datastore.Eq("enabled", pendingURI == ""),
	}
	if pendingURI != "" {
		conds = append(conds, datastore.Eq("otpAuth", pendingURI))
	}
	where := datastore.And(conds...)
	lockCutoff := now.Add(-lock).UnixMilli()
	nowMs := now.UnixMilli()

	var device store.TOTPDevice
	err := s.Store.WithinTx(ctx, func(tx context.Context) error {
		type claimState struct {
			ID              string `store:"_id"`
			Attempts        int    `store:"attempts"`
			LastAttemptTime int64  `store:"lastAttemptTime"`
		}
		unique, err := singleFactorDocument[claimState](tx, s.collection(), where, []string{"_id", "attempts", "lastAttemptTime"})
		if err != nil {
			return err
		}
		count := unique.Attempts
		if unique.LastAttemptTime <= lockCutoff {
			count = 0
		}
		if count >= max {
			return datastore.ErrNotFound
		}
		return s.collection().FindOneAndUpdate(
			tx,
			datastore.And(where, datastore.Eq("_id", unique.ID)),
			datastore.NewMutation().Set("attempts", count+1).Set("lastAttemptTime", nowMs),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&device,
		)
	})
	return device, err
}

func (s *Devices) EnabledTOTP(ctx context.Context, uuid string) (store.TOTPDevice, error) {
	var d store.TOTPDevice
	err := s.collection().FindOne(
		ctx,
		datastore.And(datastore.Eq("UUID", uuid), datastore.Eq("enabled", true)),
		datastore.FindOneOptions{},
		&d,
	)
	return d, err
}

func (s *Devices) HasEnabledTOTP(ctx context.Context, uuid string) (bool, error) {
	n, err := s.collection().Count(ctx, datastore.And(datastore.Eq("UUID", uuid), datastore.Eq("enabled", true)))
	return n != 0, err
}

func (s *Devices) SavePendingTOTP(ctx context.Context, uuid, secret, uri string, now int64) error {
	return s.collection().InsertOne(ctx, datastore.Document{
		"_id":             datastore.NewID(),
		"UUID":            uuid,
		"enabled":         false,
		"secret":          secret,
		"otpAuth":         uri,
		"backupCodeHash":  []string{},
		"attempts":        0,
		"lastAttemptTime": now,
		"createDateTime":  now,
		"editDateTime":    now,
	})
}

func (s *Devices) EnableEmail(ctx context.Context, uuid, token string, now int64) error {
	return s.Accounts.EnrollFactor(ctx, uuid, token, "email", now)
}

func (s *Devices) ConfirmTOTP(ctx context.Context, uuid, token string, device store.TOTPDevice, hashes []string, recovery string, now int64) error {
	// Step 1: Enroll factor in accounts' own store (outside verification's local transaction).
	if err := s.Accounts.EnrollFactor(ctx, uuid, token, "totp", now); err != nil {
		return err
	}
	// Step 2: Atomically activate the confirmed device and clear any stale pending devices.
	return s.Store.WithinTx(ctx, func(tx context.Context) error {
		mut := datastore.NewMutation().
			Set("enabled", true).
			Set("backupCodeHash", hashes).
			Set("recoveryCodeHash", recovery).
			Set("attempts", 0).
			Set("editDateTime", now)
		if err := store.Matched(s.collection().UpdateOne(
			tx,
			datastore.And(datastore.Eq("_id", device.ID), datastore.Eq("enabled", false)),
			mut,
			false,
		)); err != nil {
			return err
		}
		_, err := s.collection().DeleteMany(tx, datastore.And(datastore.Eq("UUID", uuid), datastore.Eq("enabled", false)))
		return err
	})
}
