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
	return port.Inspection{ID: "history", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []dbconn.IndexPlan{
			{ID: "history.watch-uuid", Collection: "video-watch-records", Keys: bson.D{{Key: "UUID", Value: 0}}},
			{ID: "history.watch-uid", Collection: "video-watch-records", Keys: bson.D{{Key: "uid", Value: 0}}},
			{ID: "history.watch-video", Collection: "video-watch-records", Keys: bson.D{{Key: "videoId", Value: 0}}},
			{ID: "history.watch-time", Collection: "video-watch-records", Keys: bson.D{{Key: "watchDateTime", Value: 0}}},
			{ID: "history.historical-day", Collection: "video-watch-records", Keys: bson.D{{Key: "UUID", Value: 0}, {Key: "videoId", Value: 0}, {Key: "watchDate", Value: 0}}, Unique: true, Legacy: true},
			{ID: "history.filter", Collection: "browsing-histories", Keys: bson.D{{Key: "uid", Value: 0}, {Key: "category", Value: 0}}, Fields: []string{"id", "lastUpdateDateTime"}},
		})
	}}
}
