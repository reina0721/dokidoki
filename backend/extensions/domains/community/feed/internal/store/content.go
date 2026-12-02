package store

import (
	"context"
	"errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"math"
)

type Database interface{ Database() *mongo.Database }
type Videos interface {
	VideoFeedSource([]string) (string, mongo.Pipeline, bson.M)
}
type Profiles interface{ LookupByUUID(string, string) bson.M }
type Feed struct {
	Database  Database
	Videos    Videos
	Profiles  Profiles
	Following Following
	Groups    Groups
}

func feedPage(ctx context.Context, c *mongo.Collection, source mongo.Pipeline, stages bson.A) (int64, []map[string]any, error) {
	cur, err := c.Aggregate(ctx, append(source, bson.D{{Key: "$facet", Value: bson.M{"count": bson.A{bson.M{"$count": "n"}}, "rows": stages}}}))
	if err != nil {
		return 0, nil, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		return 0, nil, mongo.ErrNoDocuments
	}
	var result struct {
		Count []struct{ N int64 }
		Rows  []map[string]any
	}
	if err := cur.Decode(&result); err != nil {
		return 0, nil, err
	}
	var count int64
	if len(result.Count) > 0 {
		count = result.Count[0].N
	}
	if result.Rows == nil {
		result.Rows = []map[string]any{}
	}
	return count, result.Rows, nil
}

func feedOffset(page, size int64) (int64, error) {
	if page <= 0 || size <= 0 || page-1 > math.MaxInt64/size {
		return 0, errors.New("invalid feed page")
	}
	return (page - 1) * size, nil
}

func (f *Feed) Content(ctx context.Context, authors []string, page, size int64) (int64, []map[string]any, error) {
	offset, err := feedOffset(page, size)
	if err != nil {
		return 0, nil, err
	}
	collection, source, fields := f.Videos.VideoFeedSource(authors)
	fields["uploader"], fields["uploaderNickname"] = "$profile.username", "$profile.userNickname"
	// Count matched videos even when their uploader profile is missing.
	// Pagination precedes the inner join's unwind and the per-page sort.
	steps := bson.A{f.Profiles.LookupByUUID("uploaderUUID", "profile"),
		bson.M{"$skip": offset}, bson.M{"$limit": size}, bson.M{"$unwind": "$profile"}, bson.M{"$sort": bson.M{"uploadDate": -1}}, bson.M{"$project": fields}}
	return feedPage(ctx, f.Database.Database().Collection(collection, options.Collection().SetReadPreference(readpref.Primary())), source, steps)
}
