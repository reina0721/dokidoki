package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Ledger struct {
	Clock clock.Source
	DB    Database
	Tx    transaction.Transactor
	Locks SessionLock
}

func (v Ledger) ChangeVideoVote(ctx context.Context, videoID int64, uuid, token string, down, cancel bool) (int64, error) {
	var count int64
	var alreadyActive bool
	own, opposite, timeField := upvotes, downvotes, "upvoteTime"
	if down {
		own, opposite, timeField = downvotes, upvotes, "downvoteTime"
	}
	err := v.Tx.Within(ctx, func(tx context.Context) error {
		alreadyActive = false
		uid, restore, err := v.lockAccount(tx, uuid, token)
		if err != nil {
			return err
		}
		now := clock.Now(v.Clock).UnixMilli()
		// UID-only records predate UUID storage. A record carrying an unrelated
		// populated UUID must never be claimed on the basis of its UID alone.
		owner := bson.M{"videoId": videoID, "$or": bson.A{bson.M{"UUID": uuid}, bson.M{"uid": uid, "UUID": bson.M{"$in": bson.A{nil, ""}}}}}
		deactivate := bson.M{"$set": bson.M{"invalidFlag": true, "editDateTime": now}}
		active := bson.M{"videoId": videoID, "$or": owner["$or"], "invalidFlag": false}
		coll := dbconn.Database(v.DB).Collection(own)
		if cancel {
			updated, err := coll.UpdateMany(tx, active, deactivate)
			if err != nil {
				return err
			}
			if updated.MatchedCount == 0 {
				return api.ErrAbsent
			}
		} else {
			activeCount, err := coll.CountDocuments(tx, active, options.Count().SetLimit(1))
			if err != nil {
				return err
			}
			alreadyActive = activeCount != 0
			if _, err := dbconn.Database(v.DB).Collection(opposite).UpdateMany(tx, active, deactivate); err != nil {
				return err
			}
			// Prefer a record bearing the UUID, even if a separate old UID-only vote
			// is already active. This avoids conflicts with the compound unique key.
			var existing struct {
				ID      bson.RawValue `bson:"_id"`
				Invalid *bool         `bson:"invalidFlag"`
			}
			err = coll.FindOne(tx, owner, options.FindOne().SetSort(bson.D{{Key: "UUID", Value: -1}, {Key: "_id", Value: 1}}).SetProjection(bson.M{"_id": 1, "invalidFlag": 1})).Decode(&existing)
			set := bson.M{"UUID": uuid, "uid": uid, "invalidFlag": false, "editDateTime": now, timeField: now}
			switch {
			case errors.Is(err, mongo.ErrNoDocuments):
				set["videoId"] = videoID
				set["__v"] = 0
				_, err = coll.InsertOne(tx, set)
			case err == nil:
				if existing.Invalid == nil || !*existing.Invalid {
					alreadyActive = true
					// Keep the original vote clock when an active vote is submitted again.
					delete(set, timeField)
					delete(set, "editDateTime")
				}
				if _, err = coll.UpdateOne(tx, bson.M{"_id": existing.ID}, bson.M{"$set": set}); err == nil {
					active["_id"] = bson.M{"$ne": existing.ID}
					_, err = coll.UpdateMany(tx, active, deactivate)
				}
			}
			if err != nil {
				return err
			}
		}
		count, err = coll.CountDocuments(tx, bson.M{"videoId": videoID, "invalidFlag": false})
		if err != nil {
			return err
		}
		return restore()
	})
	if err == nil && alreadyActive {
		return count, api.ErrExists
	}
	return count, err
}
