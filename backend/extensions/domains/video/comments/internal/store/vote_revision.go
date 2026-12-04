package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func (d Discussion) Vote(ctx context.Context, video, uid int64, uuid string, commentID string, down, active bool) (bool, error) {
	id, err := bson.ObjectIDFromHex(commentID)
	if err != nil {
		return false, err
	}
	db := dbconn.Database(d.DB)
	canonical := id.Hex()
	all := bson.M{"videoId": video, "commentId": bson.Regex{Pattern: "^" + canonical + "$", Options: "i"}, "invalidFlag": false, "deleteFlag": false}
	own := bson.M{"videoId": video, "commentId": all["commentId"], "invalidFlag": false, "deleteFlag": false, "uid": uid}
	var changed bool
	err = d.Tx.Within(ctx, func(tx context.Context) error {
		comments := db.Collection("video-comments")
		match := bson.M{"_id": id, "videoId": video}
		gate, err := comments.UpdateOne(tx, match, bson.M{"$inc": bson.M{"voteRevision": 1}})
		if err != nil {
			return err
		}
		if gate.MatchedCount != 1 {
			return api.ErrCommentNotFound
		}
		modified, err := d.updateVoteDocuments(tx, db, own, canonical, video, uid, uuid, down, active)
		if err != nil {
			return err
		}
		counts, err := activeVoteCounts(tx, db, all)
		if err != nil {
			return err
		}
		_, err = comments.UpdateOne(tx, match, bson.M{"$set": counts})
		changed = modified
		return err
	})
	return changed, err
}
