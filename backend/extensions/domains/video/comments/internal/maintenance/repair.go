package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func Repair(conn docconn.Connection) (port.Repair, error) {
	return docconn.NewSequenceBuilder(conn).SequenceRepair(docconn.SequencePlan{
		ID: "comments.floor", Version: 1, Namespace: "KVID-", Maximum: 1<<53 - 1, SeedEmpty: false,
		Sources: []docconn.SequenceSource{{Collection: "video-comments", Value: "commentIndex", Group: "videoId"}, {Collection: "removed-video-comments", Value: "commentIndex", Group: "videoId"}},
		Counter: func(_ context.Context, group int64) string { return "KVID-" + strconv.FormatInt(group, 10) },
	})
}

const uuidFloorRepairDef = "comments.uuidfloor.v1:reconcile-video-comment-uuid-sequences"

// RepairUUIDFloor reconciles per-videoUuid floor counters ("video-comment:<videoUuid>")
// against active and archived modern comments.
func RepairUUIDFloor(conn docconn.Connection) (port.Repair, error) {
	sum := sha256.Sum256([]byte(uuidFloorRepairDef))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"comments.uuidfloor",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 || cp.Phase == 1 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			db := docconn.Database(conn)
			if db == nil {
				return cp, false, errors.New("comments database unavailable")
			}
			active := db.Collection("video-comments")
			removed := db.Collection("removed-video-comments")
			seqs := db.Collection("sequence-values")
			lastID := string(cp.Token)

			reconcile := func(videoUUID string) error {
				maxFloor := int64(0)
				for _, col := range []*mongo.Collection{active, removed} {
					var row struct {
						Floor int64 `bson:"floor"`
					}
					err := col.FindOne(ctx, bson.M{"videoUuid": videoUUID}, options.FindOne().
						SetSort(bson.D{{Key: "floor", Value: -1}}).
						SetProjection(bson.M{"floor": 1})).Decode(&row)
					if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
						return err
					}
					if row.Floor > maxFloor {
						maxFloor = row.Floor
					}
				}
				if maxFloor <= 0 {
					return nil
				}
				seqID := "video-comment:" + videoUUID
				var cur struct {
					Val int64 `bson:"sequenceValue"`
				}
				err := seqs.FindOne(ctx, bson.M{"_id": seqID}).Decode(&cur)
				missing := errors.Is(err, mongo.ErrNoDocuments)
				if err != nil && !missing {
					return err
				}
				cp.Checked++
				if !missing && cur.Val >= maxFloor {
					return nil
				}
				cp.Pending++
				if batch.Apply {
					_, err = seqs.UpdateOne(
						ctx,
						bson.M{"_id": seqID},
						bson.M{"$max": bson.M{"sequenceValue": maxFloor}},
						options.UpdateOne().SetUpsert(true),
					)
					if err != nil {
						return err
					}
					cp.Changed++
				}
				return nil
			}

			col := active
			if cp.Phase == 1 {
				col = removed
			}
			pipeline := bson.A{
				bson.M{"$match": bson.M{"videoUuid": bson.M{"$type": "string", "$gt": lastID}}},
				bson.M{"$group": bson.M{"_id": "$videoUuid"}},
				bson.M{"$sort": bson.M{"_id": 1}},
				bson.M{"$limit": int64(batch.Limit)},
			}
			cur, err := col.Aggregate(ctx, pipeline)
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
				if cp.Phase == 0 {
					cp.Phase = 1
					cp.Token = nil
					return cp, false, nil
				}
				cp.Token = []byte(lastID)
				return cp, true, nil
			}
			cp.Token = []byte(lastID)
			return cp, false, nil
		},
	)
}

const voteCountersRepairDef = "comments.votecounters.v1:reconcile-video-comment-votes-into-video-comments"

// RepairVoteCounters reconciles cached upvotes/downvotes on video-comments from video-comment-votes.
func RepairVoteCounters(conn docconn.Connection) (port.Repair, error) {
	sum := sha256.Sum256([]byte(voteCountersRepairDef))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"comments.votecounters",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			db := docconn.Database(conn)
			if db == nil {
				return cp, false, errors.New("comments database unavailable")
			}
			comments := db.Collection("video-comments")
			votes := db.Collection("video-comment-votes")
			lastID := string(cp.Token)

			cur, err := comments.Find(ctx, bson.M{"commentId": bson.M{"$gt": lastID}}, options.Find().
				SetProjection(bson.M{"commentId": 1, "upvotes": 1, "downvotes": 1}).
				SetSort(bson.D{{Key: "commentId", Value: 1}}).
				SetLimit(int64(batch.Limit)))
			if err != nil {
				return cp, false, err
			}
			defer cur.Close(ctx)
			type row struct {
				CommentID string `bson:"commentId"`
				Upvotes   int64  `bson:"upvotes"`
				Downvotes int64  `bson:"downvotes"`
			}
			var rows []row
			if err := cur.All(ctx, &rows); err != nil {
				return cp, false, err
			}
			for _, r := range rows {
				up, err := votes.CountDocuments(ctx, bson.M{"commentId": r.CommentID, "direction": api.VoteUp})
				if err != nil {
					return cp, false, err
				}
				down, err := votes.CountDocuments(ctx, bson.M{"commentId": r.CommentID, "direction": api.VoteDown})
				if err != nil {
					return cp, false, err
				}
				cp.Checked++
				if r.Upvotes != up || r.Downvotes != down {
					cp.Pending++
					if batch.Apply {
						if _, err := comments.UpdateOne(ctx, bson.M{"commentId": r.CommentID}, bson.M{"$set": bson.M{"upvotes": up, "downvotes": down}}); err != nil {
							return cp, false, err
						}
						cp.Changed++
					}
				}
				cp.Cursor++
				lastID = r.CommentID
			}
			cp.Token = []byte(lastID)
			if len(rows) < batch.Limit {
				return cp, true, nil
			}
			return cp, false, nil
		},
	)
}
