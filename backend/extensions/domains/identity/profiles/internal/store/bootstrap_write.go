package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

type Registration struct{ Store datastore.Store }

func (Registration) NormalizeUsername(name string) string { return profile.NormalizeUsername(name) }

// Seed writes the initial profile and settings documents atomically inside profiles' own
// routed store, decoupled from accounts' database transaction.
func (s Registration) Seed(ctx context.Context, uuid string, uid int64, username string, nickname *string, created int64) error {
	if s.Store == nil {
		return errors.New("profile database unavailable")
	}
	opCtx := s.Store.DetachTx(ctx)
	lowerUsername := strings.ToLower(profile.NormalizeUsername(username))
	info := datastore.Document{
		"UUID":                 uuid,
		"uid":                  uid,
		"username":             username,
		"usernameLowerCase":    lowerUsername,
		"isUpdatedAfterReview": true,
		"editDateTime":         created,
		"createDateTime":       created,
	}
	if nickname != nil {
		info["userNickname"] = *nickname
	}
	return s.Store.WithinTx(opCtx, func(tx context.Context) error {
		if err := s.Store.Collection("user-infos").InsertOne(tx, info); err != nil {
			return err
		}
		return s.Store.Collection("user-settings").InsertOne(tx, datastore.Document{
			"UUID":           uuid,
			"uid":            uid,
			"locale":         "en",
			"timezone":       "UTC",
			"unitSystem":     "metric",
			"reducedMotion":  false,
			"themeType":      "system",
			"privacy":        datastore.Document{},
			"editDateTime":   created,
			"createDateTime": created,
		})
	})
}

// RollbackSeed removes partially seeded profile documents for an aborted registration compensation.
func (s Registration) RollbackSeed(ctx context.Context, uuid string, uid int64) error {
	if s.Store == nil || uuid == "" {
		return nil
	}
	opCtx := s.Store.DetachTx(context.WithoutCancel(ctx))
	return s.Store.WithinTx(opCtx, func(tx context.Context) error {
		_, err1 := s.Store.Collection("user-settings").DeleteOne(tx, datastore.Eq("UUID", uuid))
		_, err2 := s.Store.Collection("user-infos").DeleteOne(tx, datastore.And(datastore.Eq("UUID", uuid), datastore.Eq("uid", uid)))
		if err1 != nil {
			return err1
		}
		return err2
	})
}
