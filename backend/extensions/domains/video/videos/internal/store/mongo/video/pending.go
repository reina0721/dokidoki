package persistence

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (v Reader) PendingVideoList(ctx context.Context) ([]map[string]any, error) {
	projection := fields("videoId videoPart title image uploadDate watchedCount uploaderId duration description editDateTime uploaderInfo")
	projection["id"] = bson.M{"$toString": "$_id"}
	projection["uploader"] = bson.M{"$ifNull": bson.A{"$uploaderInfo.userNickname", "$uploaderInfo.username"}}
	pipeline := bson.A{
		bson.M{"$match": bson.M{"pendingReview": true}}, bson.M{"$sort": bson.M{"editDateTime": -1}},
		v.Profiles.PendingUploaderLookup(),
		bson.M{"$set": bson.M{"uploaderInfo": bson.M{"$ifNull": bson.A{bson.M{"$first": "$authors"}, nil}}}},
		bson.M{"$project": projection},
	}
	return v.rows(ctx, pipeline, v.Docs.SimpleCollation())
}
