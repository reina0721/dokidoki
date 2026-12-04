package persistence

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (v Reader) ByTags(ctx context.Context, ids []float64) ([]map[string]any, error) {
	all := make(bson.A, 0, len(ids))
	for _, id := range ids {
		all = append(all, bson.M{"$elemMatch": bson.M{"tagId": id}})
	}
	projection := fields(cardFields + " videoPart editDateTime videoCategory copyright videoTagList")
	projection["uploaderInfo"] = bson.M{"$ifNull": bson.A{bson.M{"$arrayElemAt": bson.A{"$author", 0}}, nil}}
	return v.projectedRows(ctx, bson.A{bson.M{"$match": bson.M{"pendingReview": false, "videoTagList": bson.M{"$all": all}}}, v.Profiles.LookupByUID("uploaderId", "author"), bson.M{"$project": projection}}, true)
}
