package persistence

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (v Reader) Exists(ctx context.Context, id int64) bool {
	count, err := v.DB.Database().Collection("videos").CountDocuments(ctx, bson.M{"videoId": id, "pendingReview": false}, options.Count().SetLimit(2))
	return err == nil && count == 1
}

func (v Reader) Detail(ctx context.Context, id int64) (map[string]any, error) {
	project := fields(cardFields + " videoPart uploaderUUID editDateTime videoCategory copyright videoTagList ensureOriginal pushToFeed")
	author := bson.M{}
	for _, name := range strings.Fields("uid username userNickname avatar userBannerImage signature") {
		author[name] = "$author." + name
	}
	project["uploaderInfo"] = author
	rows, err := v.rows(ctx, bson.A{bson.M{"$match": bson.M{"videoId": id, "pendingReview": false}}, bson.M{"$limit": 1}, v.Profiles.LookupByUUID("uploaderUUID", "author"), bson.M{"$unwind": "$author"}, bson.M{"$project": project}})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, api.ErrNotFound
	}
	return rows[0], nil
}
