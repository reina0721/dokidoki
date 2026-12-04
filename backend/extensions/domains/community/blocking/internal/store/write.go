package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *Blocks) Write(ctx context.Context, uuid, token string, m rules.BlockMutation) error {
	if uuid == "" {
		return rules.ErrBlockUserMissing
	}
	return s.Tx.Within(ctx, func(tx context.Context) error {
		value, err := s.resolveTarget(tx, uuid, m)
		if err != nil {
			return err
		}
		uid, restore, err := s.Locks.LockSession(tx, uuid, token)
		if err != nil {
			return rules.AccountLockError(err)
		}
		if !admission.AllowOrigin(tx, s.Admission, admission.Guarded) {
			// The session lock and its preimage belong to this same transaction.
			return rules.ErrBlockSession
		}
		live := dbconn.Database(s.DB).Collection("blocklists")
		match := bson.M{"operatorUUID": uuid, "type": m.Kind, "value": value}
		if m.Remove {
			err = s.archive(tx, live, match, uuid, uid)
		} else {
			err = s.insert(tx, live, match, uid, m.MaxBeforeInsert)
		}
		if err != nil {
			return err
		}
		return restore()
	})
}

func (s *Blocks) insert(ctx context.Context, live *mongo.Collection, match bson.M, uid, maxBefore int64) error {
	count, err := live.CountDocuments(ctx, bson.M{"operatorUUID": match["operatorUUID"], "type": match["type"]}, options.Count().SetLimit(maxBefore+1))
	if err != nil {
		return err
	}
	if count > maxBefore {
		return rules.ErrBlockQuota
	}
	err = live.FindOne(ctx, match, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if err == nil {
		return rules.ErrBlockExists
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	match["operatorUid"] = uid
	match["createDateTime"] = clock.Now(s.Clock).UnixMilli()
	match["__v"] = 0
	_, err = live.InsertOne(ctx, match)
	return err
}
