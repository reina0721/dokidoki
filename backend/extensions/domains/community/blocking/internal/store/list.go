package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"math"
	"time"

	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (b *Blocks) List(ctx context.Context, uuid string, q wire.BlockListQuery) ([]map[string]any, int64, error) {
	if b.Observer != nil {
		start := time.Now()
		defer func() {
			telemetry.RecordWork(ctx, b.Observer, "page", telemetry.PageWindow(q.Page, q.PageSize, 100), time.Since(start))
		}()
	}
	coll := b.Adapters.Documents(b.DB.Database(), "blocklists")
	own := bson.M{"operatorUUID": uuid, "type": q.Type}
	count, err := coll.CountDocuments(ctx, own)
	if err != nil {
		return nil, 0, err
	}
	pipeline := bson.A{bson.M{"$match": own}, bson.M{"$sort": bson.M{"createDateTime": -1}}}
	if q.Page > 0 && q.PageSize > 0 {
		if q.Page-1 > math.MaxInt64/q.PageSize {
			return nil, 0, errors.New("block list offset exceeds int64")
		}
		pipeline = append(pipeline, bson.M{"$skip": (q.Page - 1) * q.PageSize}, bson.M{"$limit": q.PageSize})
	}
	projection := bson.M{"type": 1, "value": 1, "createDateTime": 1}
	var join bson.M
	switch q.Type {
	case rules.BlockUser, rules.BlockHide:
		join = b.Profiles.LookupByUUID("value", "item")
		for _, k := range []string{"uid", "username", "userNickname", "avatar"} {
			projection[k] = "$item." + k
		}
	case rules.BlockTag:
		pipeline = append(pipeline, bson.M{"$addFields": bson.M{"tagIdInt": bson.M{"$toInt": "$value"}}})
		join = b.Tags.BlockTagLookup()
		projection["tag"] = "$item"
	}
	if join != nil {
		pipeline = append(pipeline, join, bson.M{"$unwind": bson.M{"path": "$item", "preserveNullAndEmptyArrays": true}})
	}
	rows, err := b.Adapters.AggregateRows(ctx, coll, append(pipeline, bson.M{"$project": projection}))
	return rows, count, err
}
