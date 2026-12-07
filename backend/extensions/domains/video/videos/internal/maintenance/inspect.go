// Package maintenance contains this owner's native read-only maintenance plans.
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
	return port.Inspection{ID: "videos", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "videos.active-id", Collection: "videos", Keys: bson.D{{Key: "videoId", Value: 0}}, Unique: true},
			{ID: "videos.archive-id", Collection: "removed-videos", Keys: bson.D{{Key: "videoId", Value: 0}}, Unique: true},
			{ID: "videos.pending", Collection: "videos", Keys: bson.D{{Key: "pendingReview", Value: 0}, {Key: "editDateTime", Value: 0}, {Key: "videoUuid", Value: 0}}},
			{ID: "videos.latest", Collection: "videos", Keys: bson.D{{Key: "pendingReview", Value: 0}, {Key: "uploadDate", Value: 0}, {Key: "videoId", Value: 0}}},
			{ID: "videos.popular", Collection: "videos", Keys: bson.D{{Key: "pendingReview", Value: 0}, {Key: "watchedCount", Value: 0}, {Key: "videoId", Value: 0}}},
			{ID: "videos.author-feed", Collection: "videos", Keys: bson.D{{Key: "uploaderUUID", Value: 0}, {Key: "pendingReview", Value: 0}, {Key: "uploadDate", Value: 0}, {Key: "videoId", Value: 0}}},
			{ID: "videos.tags", Collection: "videos", Keys: bson.D{{Key: "pendingReview", Value: 0}, {Key: "tagIds", Value: 0}, {Key: "uploadDate", Value: 0}}},
			{ID: "videos.partition", Collection: "videos", Keys: bson.D{{Key: "status", Value: 0}, {Key: "visibility", Value: 0}, {Key: "partition", Value: 0}, {Key: "subPartition", Value: 0}, {Key: "uploadDate", Value: 0}}},
		})
	}}
}
