package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const repairDefinition = "relationships.counters.v1:reconcile-followings-into-relationship-counters"

func Repair(conn docconn.Connection) (port.Repair, error) {
	sum := sha256.Sum256([]byte(repairDefinition))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"relationships.counters",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 || cp.Phase == 1 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			db := docconn.Database(conn)
			if db == nil {
				return cp, false, errors.New("relationships database unavailable")
			}
			edges := db.Collection("followings")
			counters := db.Collection("relationship-counters")
			lastID := string(cp.Token)
			now := time.Now().UnixMilli()

			reconcile := func(accountID string) error {
				following, err := edges.CountDocuments(ctx, bson.M{
					"followerUuid":  accountID,
					"relationType":  bson.M{"$ne": "whisper"},
					"followingType": bson.M{"$ne": "whisper"},
				})
				if err != nil {
					return err
				}
				followers, err := edges.CountDocuments(ctx, bson.M{
					"followingUuid": accountID,
					"relationType":  bson.M{"$ne": "whisper"},
					"followingType": bson.M{"$ne": "whisper"},
				})
				if err != nil {
					return err
				}
				var cur struct {
					FollowingCount int64 `bson:"followingCount"`
					FollowersCount int64 `bson:"followersCount"`
				}
				err = counters.FindOne(ctx, bson.M{"_id": accountID}).Decode(&cur)
				missing := errors.Is(err, mongo.ErrNoDocuments)
				if err != nil && !missing {
					return err
				}
				cp.Checked++
				if !missing && cur.FollowingCount == following && cur.FollowersCount == followers {
					return nil
				}
				cp.Pending++
				if batch.Apply {
					_, err = counters.UpdateOne(
						ctx,
						bson.M{"_id": accountID},
						bson.M{"$set": bson.M{
							"followingCount": following,
							"followersCount": followers,
							"updatedAt":      now,
						}},
						options.UpdateOne().SetUpsert(true),
					)
					if err != nil {
						return err
					}
					cp.Changed++
				}
				return nil
			}

			if cp.Phase == 0 {
				pipeline := bson.A{
					bson.M{"$project": bson.M{"ids": bson.A{"$followerUuid", "$followingUuid"}}},
					bson.M{"$unwind": "$ids"},
					bson.M{"$match": bson.M{"ids": bson.M{"$type": "string", "$gt": lastID}}},
					bson.M{"$group": bson.M{"_id": "$ids"}},
					bson.M{"$sort": bson.M{"_id": 1}},
					bson.M{"$limit": int64(batch.Limit)},
				}
				cur, err := edges.Aggregate(ctx, pipeline)
				if err != nil {
					return cp, false, err
				}
				defer cur.Close(ctx)
				var ids []string
				for cur.Next(ctx) {
					var row struct {
						ID string `bson:"_id"`
					}
					if err := cur.Decode(&row); err != nil {
						return cp, false, err
					}
					if row.ID != "" {
						ids = append(ids, row.ID)
					}
				}
				if err := cur.Err(); err != nil {
					return cp, false, err
				}
				for _, id := range ids {
					if err := reconcile(id); err != nil {
						return cp, false, err
					}
					cp.Cursor++
					lastID = id
				}
				if len(ids) < batch.Limit {
					cp.Phase = 1
					cp.Token = nil
					return cp, false, nil
				}
				cp.Token = []byte(lastID)
				return cp, false, nil
			}

			// Phase 1: check counter docs whose edges may have been removed out of band.
			filter := bson.M{"_id": bson.M{"$gt": lastID}}
			cur, err := counters.Find(ctx, filter, options.Find().
				SetProjection(bson.M{"_id": 1}).
				SetSort(bson.D{{Key: "_id", Value: 1}}).
				SetLimit(int64(batch.Limit)))
			if err != nil {
				return cp, false, err
			}
			defer cur.Close(ctx)
			var ids []string
			for cur.Next(ctx) {
				var row struct {
					ID string `bson:"_id"`
				}
				if err := cur.Decode(&row); err != nil {
					return cp, false, err
				}
				if row.ID != "" {
					ids = append(ids, row.ID)
				}
			}
			if err := cur.Err(); err != nil {
				return cp, false, err
			}
			for _, id := range ids {
				if err := reconcile(id); err != nil {
					return cp, false, err
				}
				cp.Cursor++
				lastID = id
			}
			if len(ids) < batch.Limit {
				cp.Token = []byte(lastID)
				return cp, true, nil
			}
			cp.Token = []byte(lastID)
			return cp, false, nil
		},
	)
}
