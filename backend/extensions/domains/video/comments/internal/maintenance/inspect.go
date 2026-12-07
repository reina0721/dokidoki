// Package maintenance contains comments' native read-only index maintenance plan.
package maintenance

import (
	"context"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type inspector interface {
	InspectMongo(context.Context, []docconn.IndexPlan) ([]port.Finding, error)
}

func Inspection(conn docconn.Connection) port.Inspection {
	return inspection(docconn.NewReader(conn))
}

func inspection(reader inspector) port.Inspection {
	return port.Inspection{ID: "comments", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "comments.id", Collection: "video-comments", Keys: bson.D{{Key: "commentId", Value: 0}}, Unique: true},
			{ID: "comments.floor", Collection: "video-comments", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "floor", Value: 0}}, Unique: true},
			{ID: "comments.target-floor", Collection: "video-comments", Keys: bson.D{{Key: "targetType", Value: 0}, {Key: "targetId", Value: 0}, {Key: "floor", Value: 0}}, Unique: true},
			{ID: "comments.hot", Collection: "video-comments", Keys: bson.D{{Key: "targetType", Value: 0}, {Key: "targetId", Value: 0}, {Key: "rootCommentId", Value: 0}, {Key: "pinned", Value: -1}, {Key: "hotScore", Value: -1}, {Key: "commentId", Value: -1}}},
			{ID: "comments.latest", Collection: "video-comments", Keys: bson.D{{Key: "targetType", Value: 0}, {Key: "targetId", Value: 0}, {Key: "rootCommentId", Value: 0}, {Key: "createdAt", Value: -1}, {Key: "commentId", Value: -1}}},
			{ID: "comments.replies", Collection: "video-comments", Keys: bson.D{{Key: "rootCommentId", Value: 0}, {Key: "createdAt", Value: 1}, {Key: "commentId", Value: 1}}},
			{ID: "comments.author-only", Collection: "video-comments", Keys: bson.D{{Key: "targetType", Value: 0}, {Key: "targetId", Value: 0}, {Key: "isTargetAuthor", Value: 0}, {Key: "rootCommentId", Value: 0}, {Key: "createdAt", Value: -1}}},
			{ID: "comments.paragraph", Collection: "video-comments", Keys: bson.D{{Key: "targetType", Value: 0}, {Key: "targetId", Value: 0}, {Key: "paragraphHash", Value: 0}, {Key: "rootCommentId", Value: 0}, {Key: "createdAt", Value: -1}}},
			{ID: "comments.moderation", Collection: "video-comments", Keys: bson.D{{Key: "targetType", Value: 0}, {Key: "targetId", Value: 0}, {Key: "moderationStatus", Value: 0}, {Key: "createdAt", Value: -1}}},
			{ID: "comments.author-export", Collection: "video-comments", Keys: bson.D{{Key: "accountId", Value: 0}, {Key: "createdAt", Value: -1}}},
			{ID: "comments.archive-id", Collection: "removed-video-comments", Keys: bson.D{{Key: "commentId", Value: 0}}, Unique: true},
			{ID: "comments.votes", Collection: "video-comment-votes", Keys: bson.D{{Key: "commentId", Value: 0}, {Key: "accountId", Value: 0}}, Unique: true},
			{ID: "comments.votes.tally", Collection: "video-comment-votes", Keys: bson.D{{Key: "commentId", Value: 0}, {Key: "direction", Value: 0}}},
		})
	}}
}
