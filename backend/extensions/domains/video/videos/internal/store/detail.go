package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (v Reader) Exists(ctx context.Context, id int64) bool {
	exists, _ := v.ExistsResult(ctx, id)
	return exists
}

// ExistsResult preserves the distinction between an unsuccessful count and a
// missing video for the HTTP owner. Existing reader clients keep the bool port.
func (v Reader) ExistsResult(ctx context.Context, id int64) (bool, error) {
	count, err := dbconn.Database(v.DB).Collection("videos").CountDocuments(ctx, bson.M{"videoId": id, "pendingReview": false}, options.Count().SetLimit(2))
	return err == nil && count == 1, err
}

func (v Reader) Detail(ctx context.Context, id int64) (map[string]any, error) {
	row, found, err := v.FindDetail(ctx, id)
	if err == nil && !found {
		return nil, api.ErrNotFound
	}
	return row, err
}

// detailProjection is serialized read-only by the driver. Construct the fixed
// public fields once; the native and versioned queries share exactly this shape.
var detailProjection = func() bson.M {
	project := fields(cardFields + " videoPart uploaderUUID editDateTime videoCategory copyright videoTagList ensureOriginal pushToFeed")
	author := bson.M{}
	for _, name := range strings.Fields("uid username userNickname avatar userBannerImage signature") {
		author[name] = "$author." + name
	}
	project["uploaderInfo"] = author
	return project
}()

func (v Reader) detailStages(id int64) bson.A {
	return bson.A{bson.M{"$match": bson.M{"videoId": id, "pendingReview": false}}, bson.M{"$limit": 1}, v.Profiles.LookupByUUID("uploaderUUID", "author"), bson.M{"$unwind": "$author"}}
}

func (v Reader) FindDetail(ctx context.Context, id int64) (map[string]any, bool, error) {
	return v.detailAt(ctx, v.Docs.Documents(dbconn.Database(v.DB), "videos"), id)
}

// Read the complete legacy cursor before returning its first row. Duplicate
// historical authors can place a failure in a subsequent batch.
func (v Reader) detailAt(ctx context.Context, collection *mongo.Collection, id int64) (map[string]any, bool, error) {
	rows, err := v.Docs.AggregateRows(ctx, collection, append(v.detailStages(id), bson.M{"$project": detailProjection}))
	if err != nil {
		return nil, false, err
	}
	if len(rows) == 0 {
		return nil, false, nil
	}
	return readDocument(rows[0], false), true, nil
}
