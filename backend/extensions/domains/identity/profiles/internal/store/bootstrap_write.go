package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Registration struct{ Database Source }

func (Registration) NormalizeUsername(name string) string { return profile.NormalizeUsername(name) }

// Seed writes the initial profile and settings documents inside the registration transaction.
func (s Registration) Seed(tx context.Context, uuid string, uid int64, username string, nickname *string, created int64) error {
	db := dbconn.Database(s.Database)
	session := mongo.SessionFromContext(tx)
	if db == nil || session == nil || !session.TransactionRunning() || session.Client() != db.Client() {
		return errors.New("profile initialization requires the registration transaction")
	}
	info := bson.M{
		"UUID":                  uuid,
		"uid":                   uid,
		"username":              username,
		"_publicDetailRevision": int64(1),
		"isUpdatedAfterReview":  true,
		"editDateTime":          created,
		"createDateTime":        created,
	}
	if nickname != nil {
		info["userNickname"] = *nickname
	}
	if _, err := db.Collection("user-infos").InsertOne(tx, info); err != nil {
		return err
	}
	_, err := db.Collection("user-settings").InsertOne(tx, bson.M{
		"UUID":           uuid,
		"uid":            uid,
		"locale":         "en",
		"timezone":       "UTC",
		"unitSystem":     "metric",
		"reducedMotion":  false,
		"themeType":      "system",
		"privacy":        bson.M{},
		"editDateTime":   created,
		"createDateTime": created,
	})
	return err
}

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func Ensure(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		if err := indexes.EnsureUniqueFields(ctx, db.Collection("user-infos"), "UUID", "uid", "username"); err != nil {
			return err
		}
		return indexes.EnsureUniqueFields(ctx, db.Collection("user-settings"), "UUID", "uid")
	}
}
