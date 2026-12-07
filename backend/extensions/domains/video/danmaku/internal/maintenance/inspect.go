// Package maintenance contains danmaku's native read-only index maintenance plan.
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
	return port.Inspection{ID: "danmaku", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "danmaku.id", Collection: "danmakus", Keys: bson.D{{Key: "danmakuId", Value: 0}}, Unique: true},
			{ID: "danmaku.timeline", Collection: "danmakus", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "timeSeconds", Value: 0}, {Key: "createdAt", Value: 0}}},
			{ID: "danmaku.part_timeline", Collection: "danmakus", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "partId", Value: 0}, {Key: "timeSeconds", Value: 0}, {Key: "createdAt", Value: 0}}},
			{ID: "danmaku.part_day", Collection: "danmakus", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "partId", Value: 0}, {Key: "dayKey", Value: 0}, {Key: "timeSeconds", Value: 0}}},
			{ID: "danmaku.part_pool", Collection: "danmakus", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "partId", Value: 0}, {Key: "pool", Value: 0}, {Key: "timeSeconds", Value: 0}}},
			{ID: "danmaku.part_pool_account", Collection: "danmakus", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "partId", Value: 0}, {Key: "pool", Value: 0}, {Key: "accountId", Value: 0}}},
			{ID: "danmaku.removed.id", Collection: "removed-danmakus", Keys: bson.D{{Key: "danmakuId", Value: 0}}, Unique: true},
			{ID: "danmaku.removed.video", Collection: "removed-danmakus", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "removedAt", Value: 0}}},
			{ID: "danmaku.upvotes.unique", Collection: "danmaku-upvotes", Keys: bson.D{{Key: "danmakuId", Value: 0}, {Key: "accountId", Value: 0}}, Unique: true},
			{ID: "danmaku.upvotes.account", Collection: "danmaku-upvotes", Keys: bson.D{{Key: "accountId", Value: 0}, {Key: "createdAt", Value: 0}}},
			{ID: "danmaku.masks.segment", Collection: "danmaku-mask-segments", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "partId", Value: 0}, {Key: "segmentIndex", Value: 0}}, Unique: true},
			{ID: "danmaku.masks.range", Collection: "danmaku-mask-segments", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "partId", Value: 0}, {Key: "startMs", Value: 0}, {Key: "endMs", Value: 0}}},
		})
	}}
}
