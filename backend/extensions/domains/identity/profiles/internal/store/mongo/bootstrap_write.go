package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Registration struct{ Database Source }

func (Registration) NormalizeUsername(name string) string { return profile.NormalizeUsername(name) }

// Seed writes the two profile documents on the transaction opened by registration.
func (s Registration) Seed(tx context.Context, uuid string, uid int64, username string, nickname *string, created int64) error {
	db := s.Database.Database()
	session := mongo.SessionFromContext(tx)
	if db == nil || session == nil || !session.TransactionRunning() || session.Client() != db.Client() {
		return errors.New("profile initialization requires the registration transaction")
	}
	info := bson.M{"UUID": uuid, "uid": uid, "username": username, "label": bson.A{}, "userLinkedAccounts": bson.A{},
		"_publicDetailRevision": int64(1), "isUpdatedAfterReview": true, "editDateTime": created, "createDateTime": created, "__v": 0}
	if nickname != nil {
		info["userNickname"] = *nickname
	}
	if _, err := db.Collection("user-infos").InsertOne(tx, info); err != nil {
		return err
	}
	_, err := db.Collection("user-settings").InsertOne(tx, bson.M{"UUID": uuid, "uid": uid,
		"userPrivaryVisibilitiesSetting": bson.A{}, "userLinkedAccountsVisibilitiesSetting": bson.A{},
		"editDateTime": created, "createDateTime": created, "__v": 0})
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
func EnsureExports(ctx context.Context, db *mongo.Database, indexes ReadViews) error {
	return indexes.EnsureReadProjection(ctx, db, "profile_rbac_identity_v1", "user-infos", "UUID", "username", "userNickname", "avatar")
}

type ReadViews interface {
	EnsureReadProjection(context.Context, *mongo.Database, string, string, ...string) error
}
