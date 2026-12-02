package persistence

import (
	"context"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Database interface{ Database() *mongo.Database }

type Documents interface {
	Documents(*mongo.Database, string, ...options.Lister[options.CollectionOptions]) *mongo.Collection
	AggregateRows(context.Context, *mongo.Collection, bson.A, ...options.Lister[options.AggregateOptions]) ([]map[string]any, error)
	SimpleCollation() *options.AggregateOptionsBuilder
}

type Profiles interface {
	LookupByUUID(localField, alias string) bson.M
	LookupByUID(localField, alias string) bson.M
	PendingUploaderLookup() bson.M
}

type Blocking interface {
	HomepageFilter(context.Context, int64, string) (mongo.Pipeline, bson.M, error)
}

type Reader struct {
	DB       Database
	Docs     Documents
	Profiles Profiles
	Blocking Blocking
}

const cardFields = "videoId title image uploadDate watchedCount uploaderId duration description"

func fields(names string) bson.M {
	projection := bson.M{}
	for _, name := range strings.Fields(names) {
		projection[name] = 1
	}
	return projection
}

type Projections struct{}

func (Projections) VideoFeedSource(authors []string) (string, mongo.Pipeline, bson.M) {
	match := bson.M{"uploaderUUID": bson.M{"$in": authors}, "pendingReview": false}
	return "videos", mongo.Pipeline{bson.D{{Key: "$match", Value: match}}}, fields(cardFields + " editDateTime")
}

func (Projections) HistoryLookup() bson.M {
	return bson.M{"$lookup": bson.M{"from": "videos", "localField": "id_number", "foreignField": "videoId", "as": "video"}}
}

func (v Reader) rows(ctx context.Context, pipeline bson.A, opts ...options.Lister[options.AggregateOptions]) ([]map[string]any, error) {
	return v.projectedRows(ctx, pipeline, false, opts...)
}

func (v Reader) projectedRows(ctx context.Context, pipeline bson.A, virtualIDs bool, opts ...options.Lister[options.AggregateOptions]) ([]map[string]any, error) {
	rows, err := v.Docs.AggregateRows(ctx, v.Docs.Documents(v.DB.Database(), "videos"), pipeline, opts...)
	for _, row := range rows {
		readDocument(row, virtualIDs)
	}
	return rows, err
}

func (v Reader) Home(ctx context.Context, viewerUID int64, bootstrapHint string) ([]map[string]any, error) {
	stages, additional, err := v.Blocking.HomepageFilter(ctx, viewerUID, bootstrapHint)
	if err != nil {
		return nil, err
	}
	projection := fields(cardFields + " editDateTime")
	projection["uploader"] = "$author.username"
	projection["uploaderNickname"] = "$author.userNickname"
	for key, value := range additional {
		projection[key] = value
	}
	pipeline := bson.A{bson.M{"$match": bson.M{"pendingReview": false}}, v.Profiles.LookupByUUID("uploaderUUID", "author")}
	for _, stage := range stages {
		pipeline = append(pipeline, stage)
	}
	// The limit precedes author unwind and sort, which determines which videos enter the homepage.
	return v.rows(ctx, append(pipeline, bson.M{"$limit": 100}, bson.M{"$unwind": "$author"}, bson.M{"$sort": bson.M{"uploadDate": -1}}, bson.M{"$project": projection}))
}
