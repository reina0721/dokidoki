package store

import (
	"context"
	"errors"
	"maps"
	"math"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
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
type CommentFilter interface {
	CommentFilter(context.Context, string, string) (mongo.Pipeline, bson.M, error)
}
type ProfileLookup interface{ LookupByUUID(string, string) bson.M }

type List struct {
	Policy   Policy
	Observer telemetry.Observer
	DB       Database
	Adapter  Documents
	Blocking CommentFilter
	Profiles ProfileLookup
}

func commentVoteLookup(collection, alias, uuid string) bson.M {
	match := bson.M{"UUID": uuid, "invalidFlag": false, "$expr": bson.M{"$eq": bson.A{"$commentId", "$$comment"}}}
	return bson.M{"$lookup": bson.M{
		"from": collection, "let": bson.M{"comment": bson.M{"$toString": "$_id"}}, "as": alias,
		"pipeline": bson.A{bson.M{"$match": match}, bson.M{"$limit": 1}, bson.M{"$project": bson.M{"_id": 1}}},
	}}
}

func (s List) Comments(ctx context.Context, id, page, size int64, uuid, token string) ([]map[string]any, int64, error) {
	var filter mongo.Pipeline
	var extra bson.M
	var err error
	if s.Policy != nil {
		var rules RuleSet
		rules, err = s.Policy.ForSession(ctx, uuid, token)
		filter, extra = contentStages(rules)
	} else {
		filter, extra, err = s.Blocking.CommentFilter(ctx, uuid, token)
	}
	if err != nil {
		return nil, 0, err
	}
	if s.Observer != nil {
		start := time.Now()
		defer func() {
			telemetry.RecordWork(ctx, s.Observer, "page", telemetry.PageWindow(page, size, 100), time.Since(start))
		}()
	}
	base := bson.A{bson.M{"$match": bson.M{"videoId": id}}}
	for _, stage := range filter {
		base = append(base, stage)
	}
	coll := s.Adapter.Documents(dbconn.Database(s.DB), "video-comments")
	counted, err := s.Adapter.AggregateRows(ctx, coll, append(base, bson.M{"$count": "count"}))
	if err != nil {
		return nil, 0, err
	}
	var count int64
	if len(counted) != 0 {
		switch n := counted[0]["count"].(type) {
		case int32:
			count = int64(n)
		case int64:
			count = n
		}
	}
	join := bson.M{"$lookup": bson.M{"from": "user-infos", "localField": "UUID", "foreignField": "UUID", "as": "author"}}
	if s.Profiles != nil {
		join = s.Profiles.LookupByUUID("UUID", "author")
	}
	stages := append(base, join,
		bson.M{"$unwind": bson.M{"path": "$author", "preserveNullAndEmptyArrays": true}},
		bson.M{"$sort": bson.M{"commentIndex": 1}})
	if page > 0 && size > 0 {
		if page-1 > math.MaxInt64/size {
			return nil, 0, errors.New("comment page offset exceeds int64")
		}
		stages = append(stages, bson.M{"$skip": (page - 1) * size}, bson.M{"$limit": size})
	}
	projection := bson.M{
		"content": 1, "commentRoute": 1, "videoId": 1, "UUID": 1, "uid": 1, "emitTime": 1, "text": 1,
		"upvoteCount": 1, "downvoteCount": 1, "commentIndex": 1, "subCommentsCount": 1, "editDateTime": 1,
		"userInfo": bson.M{"username": "$author.username", "userNickname": "$author.userNickname",
			"avatar": "$author.avatar", "signature": "$author.signature", "gender": "$author.gender"},
	}
	maps.Copy(projection, extra)
	projection["isUpvote"], projection["isDownvote"] = bson.M{"$literal": false}, bson.M{"$literal": false}
	if uuid != "" && token != "" {
		stages = append(stages, commentVoteLookup("video-comment-upvotes", "up", uuid), commentVoteLookup("video-comment-downvotes", "down", uuid))
		projection["isUpvote"] = bson.M{"$gt": bson.A{bson.M{"$size": "$up"}, 0}}
		projection["isDownvote"] = bson.M{"$gt": bson.A{bson.M{"$size": "$down"}, 0}}
	}
	rows, err := s.Adapter.AggregateRows(ctx, coll, append(stages, bson.M{"$project": projection}))
	for _, row := range rows {
		if id, ok := row["_id"].(bson.ObjectID); ok {
			row["_id"] = id.Hex()
		}
	}
	return rows, count, err
}
