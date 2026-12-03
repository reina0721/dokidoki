package persistence

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (v Reader) Exists(ctx context.Context, id int64) bool {
	exists, _ := v.ExistsResult(ctx, id)
	return exists
}

// ExistsResult preserves the distinction between an unsuccessful count and a
// missing video for the HTTP owner. Existing reader clients keep the bool port.
func (v Reader) ExistsResult(ctx context.Context, id int64) (bool, error) {
	count, err := v.DB.Database().Collection("videos").CountDocuments(ctx, bson.M{"videoId": id, "pendingReview": false}, options.Count().SetLimit(2))
	return err == nil && count == 1, err
}

func (v Reader) Detail(ctx context.Context, id int64) (map[string]any, error) {
	row, found, err := v.FindDetail(ctx, id)
	if err == nil && !found {
		return nil, api.ErrNotFound
	}
	return row, err
}

func (v Reader) FindDetail(ctx context.Context, id int64) (map[string]any, bool, error) {
	project := fields(cardFields + " videoPart uploaderUUID editDateTime videoCategory copyright videoTagList ensureOriginal pushToFeed")
	author := bson.M{}
	for _, name := range strings.Fields("uid username userNickname avatar userBannerImage signature") {
		author[name] = "$author." + name
	}
	project["uploaderInfo"] = author
	rows, err := v.rows(ctx, bson.A{bson.M{"$match": bson.M{"videoId": id, "pendingReview": false}}, bson.M{"$limit": 1}, v.Profiles.LookupByUUID("uploaderUUID", "author"), bson.M{"$unwind": "$author"}, bson.M{"$project": project}})
	if err != nil {
		return nil, false, err
	}
	if len(rows) == 0 {
		return nil, false, nil
	}
	return rows[0], true, nil
}
