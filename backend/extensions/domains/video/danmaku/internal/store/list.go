package store

import (
	"context"
	"maps"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Database = dbconn.Connection
type Documents interface {
	Documents(*mongo.Database, string, ...options.Lister[options.CollectionOptions]) *mongo.Collection
	AggregateRows(context.Context, *mongo.Collection, bson.A, ...options.Lister[options.AggregateOptions]) ([]map[string]any, error)
}
type Visibility interface {
	DanmakuFilter(context.Context, int64, string) (mongo.Pipeline, bson.M, error)
}

type List struct {
	Policy   Policy
	DB       Database
	Adapter  Documents
	Blocking Visibility
}

func (s List) Danmaku(ctx context.Context, videoID, uid int64, hint string) ([]map[string]any, error) {
	var filter mongo.Pipeline
	var fields bson.M
	var err error
	if s.Policy != nil {
		var rules RuleSet
		rules, err = s.Policy.ForHint(ctx, uid, hint)
		filter, fields = contentStages(rules)
	} else {
		filter, fields, err = s.Blocking.DanmakuFilter(ctx, uid, hint)
	}
	if err != nil {
		return nil, err
	}
	stages := bson.A{bson.M{"$match": bson.M{"videoId": videoID}}}
	for _, stage := range filter {
		stages = append(stages, stage)
	}
	projection := bson.M{
		"videoId": 1, "UUID": 1, "uid": 1, "uuid": "$UUID", "time": 1, "text": 1,
		"color": 1, "mode": 1, "enableRainbow": 1, "editDateTime": 1,
		"fontSize": bson.M{"$cond": bson.A{bson.M{"$in": bson.A{"$fontSize", bson.A{"small", "medium", "large"}}}, "$fontSize", "medium"}},
	}
	maps.Copy(projection, fields)
	stages = append(stages, bson.M{"$sort": bson.M{"editDateTime": 1}}, bson.M{"$project": projection})
	rows, err := s.Adapter.AggregateRows(ctx, s.Adapter.Documents(dbconn.Database(s.DB), "danmakus"), stages)
	for _, row := range rows {
		if id, ok := row["_id"].(bson.ObjectID); ok {
			row["_id"] = id.Hex()
		}
	}
	return rows, err
}
