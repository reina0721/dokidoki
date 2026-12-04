package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (d Discussion) RemoveComment(ctx context.Context, uuid string, uid int64, id float64, route string, admin bool) error {
	return d.Tx.Within(ctx, func(tx context.Context) error {
		match := bson.M{"videoId": id, "commentRoute": route}
		coll := d.Adapter.Documents(dbconn.Database(d.DB), "video-comments")
		fields := bson.M{"commentRoute": 1, "videoId": 1, "UUID": 1, "uid": 1, "emitTime": 1, "text": 1, "upvoteCount": 1, "downvoteCount": 1, "commentIndex": 1, "subComments": 1, "subCommentsCount": 1, "editDateTime": 1}
		var row map[string]any
		err := coll.FindOne(tx, match, options.FindOne().SetProjection(fields)).Decode(&row)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrCommentNotFound
		}
		if err != nil {
			return err
		}
		if !admin {
			own, err := coll.CountDocuments(tx, bson.M{"_id": row["_id"], "uid": uid}, options.Count().SetLimit(1))
			if err != nil {
				return err
			}
			if own != 1 {
				return api.ErrCommentOwner
			}
		}
		row["_operatorUUID_"], row["_operatorUid_"], row["editDateTime"], row["__v"] = uuid, uid, clock.Now(d.Clock).UnixMilli(), 0
		if _, err = dbconn.Database(d.DB).Collection("removed-video-comments").InsertOne(tx, row); err != nil {
			return err
		}
		deleted, err := coll.DeleteOne(tx, bson.M{"_id": row["_id"]})
		if err == nil && deleted.DeletedCount != 1 {
			return api.ErrCommentNotFound
		}
		return err
	})
}
