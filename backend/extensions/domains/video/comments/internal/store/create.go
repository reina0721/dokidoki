package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Sender interface {
	CommentSender(context.Context, int64) (map[string]any, error)
}
type Discussion struct {
	Clock    clock.Source
	DB       Database
	Tx       transaction.Transactor
	Profiles Sender
	Adapter  Documents
}

func (d Discussion) CreateComment(ctx context.Context, uuid string, uid int64, id float64, text string) (map[string]any, error) {
	video := strconv.FormatFloat(id, 'f', -1, 64)
	var out map[string]any
	create := func(tx context.Context) error {
		floor, err := d.nextCommentIndex(tx, video, id)
		if err != nil {
			return err
		}
		now := clock.Now(d.Clock).UnixMilli()
		doc := bson.M{"_id": bson.NewObjectID(), "commentRoute": video + "." + strconv.FormatInt(floor, 10), "videoId": id, "uid": uid, "UUID": uuid, "text": text, "commentIndex": floor, "emitTime": now, "upvoteCount": 0, "downvoteCount": 0, "subComments": bson.A{}, "subCommentsCount": 0, "editDateTime": now, "__v": 0}
		if _, err = dbconn.Database(d.DB).Collection("video-comments").InsertOne(tx, doc); err != nil {
			return err
		}
		sender, err := d.Profiles.CommentSender(tx, uid)
		if errors.Is(err, mongo.ErrNoDocuments) || (sender == nil && err == nil) {
			return api.ErrCommentSender
		}
		if err != nil {
			return err
		}
		delete(sender, "_id")
		delete(doc, "__v")
		if id, ok := doc["_id"].(bson.ObjectID); ok {
			doc["_id"] = id.Hex()
		}
		doc["userInfo"], doc["isUpvote"], doc["isDownvote"] = sender, false, false
		out = doc
		return nil
	}
	err := d.Tx.Within(ctx, create)
	if errors.Is(err, errSequenceContended) {
		err = d.Tx.Within(ctx, create)
	}
	return out, err
}
