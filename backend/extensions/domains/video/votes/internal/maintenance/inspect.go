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
	return port.Inspection{ID: "votes", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []dbconn.IndexPlan{
			{ID: "votes.up-identity", Collection: "video-upvotes", Keys: bson.D{{Key: "videoId", Value: 0}, {Key: "UUID", Value: 0}}, Unique: true},
			{ID: "votes.up-actor", Collection: "video-upvotes", Keys: bson.D{{Key: "UUID", Value: 0}}},
			{ID: "votes.up-video", Collection: "video-upvotes", Keys: bson.D{{Key: "videoId", Value: 0}}},
			{ID: "votes.down-identity", Collection: "video-downvotes", Keys: bson.D{{Key: "videoId", Value: 0}, {Key: "UUID", Value: 0}}, Unique: true},
			{ID: "votes.down-actor", Collection: "video-downvotes", Keys: bson.D{{Key: "UUID", Value: 0}}},
			{ID: "votes.down-video", Collection: "video-downvotes", Keys: bson.D{{Key: "videoId", Value: 0}}},
		})
	}}
}
