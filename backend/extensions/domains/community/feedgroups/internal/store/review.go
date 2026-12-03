package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/naturalkey"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (g *FeedGroups) Edit(ctx context.Context, owner, id, name, cover string) (bson.M, error) {
	now := clock.Now(g.Clock).UnixMilli()
	where := bson.M{"feedGroupUuid": id, "feedGroupCreatorUuid": owner}
	set := bson.M{"feedGroupName": name, "customCover": cover, "isUpdatedAfterReview": true, "editDateTime": now}
	after := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var row bson.M
	err := g.collection().FindOneAndUpdate(ctx, where, bson.M{"$set": set}, after).Decode(&row)
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return row, err
	}
	err = g.collection().FindOne(ctx, bson.M{"feedGroupUuid": id, "feedGroupCreatorUuid": bson.M{"$ne": owner}}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if err == nil {
		return nil, mongo.ErrNoDocuments
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}
	// Only seed an unclaimed ID. The primary key serializes simultaneous claims
	// without imposing a unique index on already populated collections.
	where["_id"] = bson.ObjectID(naturalkey.Digest12("feed-group", id))
	insert := bson.M{"uuidList": []string{}, "createDateTime": now, "__v": 0}
	err = g.collection().FindOneAndUpdate(ctx, where, bson.M{"$set": set, "$setOnInsert": insert}, after.SetUpsert(true)).Decode(&row)
	return row, err
}
func (g *FeedGroups) Approve(ctx context.Context, id string) (acknowledged, changed bool, err error) {
	r, err := g.collection().UpdateOne(ctx, bson.M{"feedGroupUuid": id}, bson.M{"$set": bson.M{"isUpdatedAfterReview": false, "editDateTime": clock.Now(g.Clock).UnixMilli()}})
	if err != nil || r == nil {
		return false, false, err
	}
	return r.Acknowledged, r.ModifiedCount > 0, nil
}
func (g *FeedGroups) DeleteOwned(ctx context.Context, id, owner string) error {
	_, err := g.collection().DeleteOne(ctx, bson.M{"feedGroupUuid": id, "feedGroupCreatorUuid": owner})
	return err
}
func (g *FeedGroups) AdminDelete(ctx context.Context, id string) (acknowledged, changed bool, err error) {
	r, err := g.collection().DeleteOne(ctx, bson.M{"feedGroupUuid": id})
	if err != nil || r == nil {
		return false, false, err
	}
	return r.Acknowledged, r.DeletedCount > 0, nil
}
