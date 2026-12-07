package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

const visitorTTLSeconds int32 = 90 * 24 * 3600

type Registration struct{ Database Source }

func (Registration) NormalizeUsername(name string) string { return profile.NormalizeUsername(name) }

// Seed writes the initial profile and settings documents in profiles' own routed store,
// decoupled from accounts' database transaction. If user-settings insertion fails, the
// newly inserted user-infos document is immediately rolled back inside profiles' store.
func (s Registration) Seed(ctx context.Context, uuid string, uid int64, username string, nickname *string, created int64) error {
	db := docconn.Database(s.Database)
	if db == nil {
		return errors.New("profile database unavailable")
	}
	opCtx := docconn.Independent(ctx)
	lowerUsername := strings.ToLower(profile.NormalizeUsername(username))
	info := bson.M{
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
	infosCol := db.Collection("user-infos", options.Collection().SetWriteConcern(writeconcern.Majority()))
	settingsCol := db.Collection("user-settings", options.Collection().SetWriteConcern(writeconcern.Majority()))
	if _, err := infosCol.InsertOne(opCtx, info); err != nil {
		return err
	}
	if _, err := settingsCol.InsertOne(opCtx, bson.M{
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
	}); err != nil {
		_, _ = infosCol.DeleteOne(context.WithoutCancel(opCtx), bson.M{"UUID": uuid, "uid": uid})
		return err
	}
	return nil
}

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func Ensure(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		infos := db.Collection("user-infos")
		if err := indexes.EnsureUniqueFields(ctx, infos, "UUID", "uid", "username"); err != nil {
			return err
		}
		if _, err := infos.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{
				Keys: bson.D{{Key: "usernameLowerCase", Value: 1}},
				Options: options.Index().
					SetName("usernameLowerCase_unique_partial").
					SetUnique(true).
					SetPartialFilterExpression(bson.M{
						"usernameLowerCase": bson.M{"$type": "string", "$gt": ""},
					}),
			},
			{
				Keys: bson.D{{Key: "isUpdatedAfterReview", Value: 1}, {Key: "uid", Value: 1}},
			},
			{
				Keys: bson.D{{Key: "editDateTime", Value: -1}, {Key: "UUID", Value: -1}},
			},
			{
				Keys: bson.D{{Key: "mood.expiresAt", Value: 1}},
				Options: options.Index().
					SetName("mood_expiresAt_partial").
					SetPartialFilterExpression(bson.M{
						"mood.expiresAt": bson.M{"$gt": int64(0)},
					}),
			},
		}); err != nil {
			return err
		}
		if err := indexes.EnsureUniqueFields(ctx, db.Collection("user-settings"), "UUID", "uid"); err != nil {
			return err
		}
		visitors := db.Collection("space-visitors")
		_, err := visitors.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{
				Keys:    bson.D{{Key: "spaceAccountId", Value: 1}, {Key: "visitorAccountId", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{{Key: "spaceAccountId", Value: 1}, {Key: "visitedAt", Value: -1}},
			},
			{
				Keys:    bson.D{{Key: "visitedAtDate", Value: 1}},
				Options: options.Index().SetExpireAfterSeconds(visitorTTLSeconds),
			},
		})
		return err
	}
}
