package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const repairDefinition = "votes.counters.v1:reconcile-video-votes-into-video-vote-counters"

func Repair(conn docconn.Connection) (port.Repair, error) {
	sum := sha256.Sum256([]byte(repairDefinition))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"votes.counters",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 || cp.Phase == 1 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			db := docconn.Database(conn)
			if db == nil {
				return cp, false, errors.New("votes database unavailable")
			}
			votes := db.Collection("video-votes")
			counters := db.Collection("video-vote-counters")
			lastID := string(cp.Token)
			now := time.Now().UnixMilli()

			reconcile := func(videoUUID string) error {
				up, err := votes.CountDocuments(ctx, bson.M{"videoUuid": videoUUID, "direction": api.DirectionUp})
				if err != nil {
					return err
				}
				down, err := votes.CountDocuments(ctx, bson.M{"videoUuid": videoUUID, "direction": api.DirectionDown})
				if err != nil {
					return err
				}
				var cur struct {
					Upvotes   int64 `bson:"upvotes"`
					Downvotes int64 `bson:"downvotes"`
				}
				err = counters.FindOne(ctx, bson.M{"_id": videoUUID}).Decode(&cur)
				missing := errors.Is(err, mongo.ErrNoDocuments)
				if err != nil && !missing {
					return err
				}
				cp.Checked++
				if !missing && cur.Upvotes == up && cur.Downvotes == down {
					return nil
				}
				cp.Pending++
				if batch.Apply {
					_, err = counters.UpdateOne(
						ctx,
						bson.M{"_id": videoUUID},
						bson.M{"$set": bson.M{
							"upvotes":   up,
							"downvotes": down,
							"updatedAt": now,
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
					bson.M{"$match": bson.M{"videoUuid": bson.M{"$type": "string", "$gt": lastID}}},
					bson.M{"$group": bson.M{"_id": "$videoUuid"}},
					bson.M{"$sort": bson.M{"_id": 1}},
					bson.M{"$limit": int64(batch.Limit)},
				}
				cur, err := votes.Aggregate(ctx, pipeline)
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

			cur, err := counters.Find(ctx, bson.M{"_id": bson.M{"$gt": lastID}}, options.Find().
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
