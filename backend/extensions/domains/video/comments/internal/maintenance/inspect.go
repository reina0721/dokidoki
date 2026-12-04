// Package maintenance contains this owner's native read-only maintenance plans.
package maintenance

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type inspector interface {
	InspectMongo(context.Context, []dbconn.IndexPlan) ([]port.Finding, error)
}

func Inspection(conn dbconn.Connection) port.Inspection {
	return inspection(dbconn.NewReader(conn))
}

func inspection(reader inspector) port.Inspection {
	return port.Inspection{ID: "comments", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []dbconn.IndexPlan{
			{ID: "comments.route", Collection: "video-comments", Keys: bson.D{{Key: "commentRoute", Value: 0}}, Unique: true, Fields: []string{"voteRevision"}},
			{ID: "comments.archive-route", Collection: "removed-video-comments", Keys: bson.D{{Key: "commentRoute", Value: 0}}, Unique: true},
			{ID: "comments.list", Collection: "video-comments", Keys: bson.D{{Key: "videoId", Value: 0}, {Key: "commentIndex", Value: 1}}},
			{ID: "comments.up", Collection: "video-comment-upvotes", Keys: bson.D{{Key: "commentId", Value: 0}, {Key: "UUID", Value: 0}, {Key: "invalidFlag", Value: 0}}},
			{ID: "comments.down", Collection: "video-comment-downvotes", Keys: bson.D{{Key: "commentId", Value: 0}, {Key: "UUID", Value: 0}, {Key: "invalidFlag", Value: 0}}},
		})
	}}
}
