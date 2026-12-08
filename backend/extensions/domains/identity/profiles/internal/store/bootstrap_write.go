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

// Seed writes the initial profile and settings documents in profiles' own routed store,
// decoupled from accounts' database transaction. If user-settings insertion fails, the
// newly inserted user-infos document is immediately rolled back inside profiles' store.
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
	infosCol := s.Store.Collection("user-infos")
	settingsCol := s.Store.Collection("user-settings")
	if err := infosCol.InsertOne(opCtx, info); err != nil {
		return err
	}
	if err := settingsCol.InsertOne(opCtx, datastore.Document{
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
	}); err != nil {
		_, _ = infosCol.DeleteOne(context.WithoutCancel(opCtx), datastore.And(datastore.Eq("UUID", uuid), datastore.Eq("uid", uid)))
		return err
	}
	return nil
}
