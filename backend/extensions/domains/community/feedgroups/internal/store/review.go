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
	var row bson.M
	err := g.withCover(ctx, owner, id, cover, func(tx context.Context) error { var e error; row, e = g.edit(tx, owner, id, name, cover); return e })
	if err != nil {
		return nil, err
	}
	return row, nil
}
func (g *FeedGroups) edit(ctx context.Context, owner, id, name, cover string) (bson.M, error) {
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
	_, _, err := g.delete(ctx, bson.M{"feedGroupUuid": id, "feedGroupCreatorUuid": owner}, id)
	return err
}
func (g *FeedGroups) AdminDelete(ctx context.Context, id string) (acknowledged, changed bool, err error) {
	return g.delete(ctx, bson.M{"feedGroupUuid": id}, id)
}
func (g *FeedGroups) delete(ctx context.Context, filter bson.M, id string) (ack, changed bool, err error) {
	if g.References != nil {
		err = g.Tx.Within(ctx, func(tx context.Context) error {
			var deleted struct {
				Owner string `bson:"feedGroupCreatorUuid"`
			}
			e := g.collection().FindOneAndDelete(tx, filter, options.FindOneAndDelete().SetProjection(bson.M{"feedGroupCreatorUuid": 1})).Decode(&deleted)
			if errors.Is(e, mongo.ErrNoDocuments) {
				changed = false
				return nil
			}
			if e != nil {
				return e
			}
			changed = true
			if deleted.Owner == "" {
				return nil
			}
			return g.References.Detach(tx, deleted.Owner, "group-cover", "group/"+id, "cover")
		})
		return err == nil, err == nil && changed, err
	}
	r, err := g.collection().DeleteOne(ctx, filter)
	if err != nil || r == nil {
		return false, false, err
	}
	return r.Acknowledged, r.DeletedCount > 0, nil
}
