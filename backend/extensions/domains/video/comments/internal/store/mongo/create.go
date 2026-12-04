package persistence

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"

	"go.mongodb.org/mongo-driver/v2/bson"

	"strconv"
)

type Discussion struct {
	Clock   clock.Source
	DB      Database
	Tx      transaction.Transactor
	Adapter Documents
}

func (d Discussion) InsertComment(tx context.Context, uuid string, uid int64, id float64, text string, now int64) (api.Comment, error) {
	video := strconv.FormatFloat(id, 'f', -1, 64)
	floor, err := d.nextCommentIndex(tx, video, id)
	if err != nil {
		return api.Comment{}, err
	}

	doc := bson.M{"_id": bson.NewObjectID(), "commentRoute": video + "." + strconv.FormatInt(floor, 10), "videoId": id, "uid": uid, "UUID": uuid, "text": text, "commentIndex": floor, "emitTime": now, "upvoteCount": 0, "downvoteCount": 0, "subComments": bson.A{}, "subCommentsCount": 0, "editDateTime": now, "__v": 0}
	if _, err = d.DB.Database().Collection("video-comments").InsertOne(tx, doc); err != nil {
		return api.Comment{}, err
	}
	doc["_id"] = doc["_id"].(bson.ObjectID).Hex()
	return project(doc), nil
}
