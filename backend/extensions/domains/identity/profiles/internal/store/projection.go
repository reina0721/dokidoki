package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Projection struct {
	Database Source
	Adapter  Documents
}

func (Projection) RBACInfoProjection() mongo.Pipeline {
	return mongo.Pipeline{
		{{Key: "$lookup", Value: bson.D{
			{Key: "from", Value: "user-infos"}, {Key: "localField", Value: "UUID"},
			{Key: "foreignField", Value: "UUID"}, {Key: "as", Value: "userInfo"},
		}}},
		{{Key: "$unwind", Value: "$userInfo"}},
	}
}

func (Projection) LookupByUUID(localField, alias string) bson.M {
	return bson.M{"$lookup": bson.M{"from": "user-infos", "localField": localField, "foreignField": "UUID", "as": alias}}
}
func (Projection) LookupByUID(localField, alias string) bson.M {
	return bson.M{"$lookup": bson.M{"from": "user-infos", "localField": localField, "foreignField": "uid", "as": alias}}
}
func (Projection) PendingUploaderLookup() bson.M {
	fields := profileProjection("UUID uid username userNickname avatar userBannerImage signature gender label userBirthday userProfileMarkdown userLinkedAccounts userWebsite isUpdatedAfterReview editOperatorUUID editDateTime createDateTime __v")
	fields["id"] = bson.M{"$toString": "$_id"}
	return bson.M{"$lookup": bson.M{"from": "user-infos", "localField": "uploaderId", "foreignField": "uid", "pipeline": bson.A{bson.M{"$limit": 1}, bson.M{"$project": fields}}, "as": "authors"}}
}
func (p Projection) CommentSender(ctx context.Context, uid int64) (map[string]any, error) {
	return oneProfile(p.Adapter.Documents(p.Database.Database(), "user-infos").FindOne(ctx, bson.M{"uid": uid}, options.FindOne().SetProjection(profileProjection("username userNickname avatar userBannerImage signature gender"))))
}
func (p Projection) CheckUploader(ctx context.Context, uuid string) error {
	return p.Database.Database().Collection("user-infos").FindOne(ctx, bson.M{"UUID": uuid}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
}
