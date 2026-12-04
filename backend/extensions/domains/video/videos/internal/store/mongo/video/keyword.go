package persistence

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (v Reader) ByKeywords(ctx context.Context, ids []int64) ([]map[string]any, error) {
	projection := fields(cardFields)
	projection["_id"] = 0
	projection["uploader"] = "$author.username"
	return v.rows(ctx, bson.A{
		bson.M{"$match": bson.M{"videoId": bson.M{"$in": ids}, "pendingReview": false}},
		bson.M{"$group": bson.M{"_id": "$videoId", "video": bson.M{"$first": "$$ROOT"}}},
		bson.M{"$replaceRoot": bson.M{"newRoot": "$video"}},
		v.Profiles.LookupByUUID("uploaderUUID", "author"), bson.M{"$unwind": "$author"},
		bson.M{"$addFields": bson.M{"searchOrder": bson.M{"$indexOfArray": bson.A{ids, "$videoId"}}}},
		bson.M{"$sort": bson.M{"searchOrder": 1}}, bson.M{"$project": projection},
	})
}
