package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type lockFailure string

func (e lockFailure) AccountLockReason() string { return string(e) }
func (e lockFailure) Error() string {
	if e == "user" {
		return "account UID missing"
	}
	return "invalid account session"
}
func (e lockFailure) Is(other error) bool {
	var target interface{ AccountLockReason() string }
	return errors.As(other, &target) && target.AccountLockReason() == string(e)
}

const ErrAccountLockUser lockFailure = "user"
const ErrAccountLockSession lockFailure = "session"

// LockSession verifies the account and active session token in accounts' own routed store.
func (s *Store) LockSession(ctx context.Context, uuid, token string) (int64, func() error, error) {
	opCtx := docconn.Independent(ctx)
	accounts := docconn.Database(s.db).Collection("user-auths")
	filter := bson.M{"UUID": uuid, "token": token}
	var previous struct {
		UID int64 `bson:"uid"`
	}
	err := mongo.ErrNoDocuments
	if token != "" {
		err = accounts.FindOne(opCtx, filter, options.FindOne().SetProjection(bson.M{"uid": 1})).Decode(&previous)
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		var owner struct {
			UID int64 `bson:"uid"`
		}
		err = accounts.FindOne(opCtx, bson.M{"UUID": uuid}, options.FindOne().SetProjection(bson.M{"uid": 1})).Decode(&owner)
		if errors.Is(err, mongo.ErrNoDocuments) || (err == nil && owner.UID == 0) {
			return 0, nil, ErrAccountLockUser
		}
		if err == nil {
			return 0, nil, ErrAccountLockSession
		}
	}
	if err != nil {
		return 0, nil, err
	}
	if previous.UID == 0 {
		return 0, nil, ErrAccountLockUser
	}
	return previous.UID, func() error { return nil }, nil
}
