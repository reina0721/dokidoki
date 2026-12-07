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
	return port.Inspection{ID: "history", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "history.watch-day", Collection: "video-watch-records", Keys: bson.D{{Key: "accountId", Value: 0}, {Key: "videoId", Value: 0}, {Key: "watchDay", Value: 0}}, Unique: true},
			{ID: "history.unique-entry", Collection: "browsing-histories", Keys: bson.D{{Key: "accountId", Value: 0}, {Key: "targetType", Value: 0}, {Key: "targetId", Value: 0}}, Unique: true},
			{ID: "history.list", Collection: "browsing-histories", Keys: bson.D{{Key: "accountId", Value: 0}, {Key: "targetType", Value: 0}, {Key: "updatedAt", Value: 0}}},
			{ID: "history.all", Collection: "browsing-histories", Keys: bson.D{{Key: "accountId", Value: 0}, {Key: "updatedAt", Value: 0}, {Key: "targetId", Value: 0}}},
			{ID: "history.playback-progress-unique", Collection: "playback-progress", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "videoUuid", Value: 1}}, Unique: true},
			{ID: "history.playback-progress-recent", Collection: "playback-progress", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "updatedAt", Value: -1}}},
			{ID: "history.watch-later-unique", Collection: "watch-later-items", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "targetType", Value: 1}, {Key: "targetId", Value: 1}}, Unique: true},
			{ID: "history.watch-later-pos", Collection: "watch-later-items", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "position", Value: 1}}},
			{ID: "history.watch-later-added", Collection: "watch-later-items", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "addedAt", Value: -1}}},
			{ID: "history.consumption-unique", Collection: "consumption-progress", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "targetType", Value: 1}, {Key: "targetId", Value: 1}}, Unique: true},
			{ID: "history.consumption-recent", Collection: "consumption-progress", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "updatedAt", Value: -1}}},
			{ID: "history.consumption-genre", Collection: "consumption-progress", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "targetType", Value: 1}, {Key: "updatedAt", Value: -1}}},
		})
	}}
}
