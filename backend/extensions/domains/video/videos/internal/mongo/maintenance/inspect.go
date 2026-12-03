// Package maintenance contains this owner's native read-only maintenance plans.
package maintenance

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type plan = struct {
	ID, Collection string
	Keys           bson.D
	Fields         []string
	Unique, Legacy bool
}
type Inspector interface {
	InspectMongo(context.Context, []plan) ([]port.Finding, error)
}

func Inspection(reader Inspector) port.Inspection {
	return port.Inspection{ID: "videos", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []plan{
			{ID: "videos.active-id", Collection: "videos", Keys: bson.D{{Key: "videoId", Value: 0}}, Unique: true},
			{ID: "videos.archive-id", Collection: "removed-videos", Keys: bson.D{{Key: "videoId", Value: 0}}, Unique: true},
			{ID: "videos.pending", Collection: "videos", Keys: bson.D{{Key: "pendingReview", Value: 0}}, Fields: []string{"editDateTime"}},
		})
	}}
}
