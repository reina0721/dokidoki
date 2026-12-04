package persistence

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Joined interface{ RequireJoined(context.Context) error }
type Facts struct {
	Votes
	Boundary Joined
}

func (v Facts) collection(ctx context.Context, down bool) (*mongo.Collection, error) {
	if err := v.Boundary.RequireJoined(ctx); err != nil {
		return nil, err
	}
	name := upvotes
	if down {
		name = downvotes
	}
	return v.DB.Database().Collection(name), nil
}
func owned(v ballot.Owner) bson.M {
	return bson.M{"videoId": v.Video, "$or": bson.A{bson.M{"UUID": v.UUID}, bson.M{"uid": v.UID, "UUID": bson.M{"$in": bson.A{nil, ""}}}}}
}
func active(v ballot.Owner) bson.M { q := owned(v); q["invalidFlag"] = false; return q }
func retired(now int64) bson.M {
	return bson.M{"$set": bson.M{"invalidFlag": true, "editDateTime": now}}
}
func (v Facts) Active(ctx context.Context, o ballot.Owner, down bool) (bool, error) {
	c, err := v.collection(ctx, down)
	if err != nil {
		return false, err
	}
	n, err := c.CountDocuments(ctx, active(o), options.Count().SetLimit(1))
	return n > 0, err
}
func (v Facts) Deactivate(ctx context.Context, o ballot.Owner, down bool, now int64) (int64, error) {
	c, err := v.collection(ctx, down)
	if err != nil {
		return 0, err
	}
	res, err := c.UpdateMany(ctx, active(o), retired(now))
	if err != nil {
		return 0, err
	}
	return res.MatchedCount, nil
}
func (v Facts) Activate(ctx context.Context, o ballot.Owner, down bool, now int64) (bool, error) {
	c, err := v.collection(ctx, down)
	if err != nil {
		return false, err
	}
	var existing struct {
		ID      bson.RawValue `bson:"_id"`
		Invalid *bool         `bson:"invalidFlag"`
	}
	err = c.FindOne(ctx, owned(o), options.FindOne().SetSort(bson.D{{Key: "UUID", Value: -1}, {Key: "_id", Value: 1}}).SetProjection(bson.M{"_id": 1, "invalidFlag": 1})).Decode(&existing)
	key := "upvoteTime"
	if down {
		key = "downvoteTime"
	}
	set := bson.M{"UUID": o.UUID, "uid": o.UID, "invalidFlag": false, "editDateTime": now, key: now}
	if errors.Is(err, mongo.ErrNoDocuments) {
		set["videoId"] = o.Video
		set["__v"] = 0
		_, err = c.InsertOne(ctx, set)
		return false, err
	}
	if err != nil {
		return false, err
	}
	prior := existing.Invalid == nil || !*existing.Invalid
	if prior {
		delete(set, key)
		delete(set, "editDateTime")
	}
	if _, err = c.UpdateOne(ctx, bson.M{"_id": existing.ID}, bson.M{"$set": set}); err != nil {
		return false, err
	}
	others := active(o)
	others["_id"] = bson.M{"$ne": existing.ID}
	_, err = c.UpdateMany(ctx, others, retired(now))
	return prior, err
}
func (v Facts) Count(ctx context.Context, id int64, down bool) (int64, error) {
	c, err := v.collection(ctx, down)
	if err != nil {
		return 0, err
	}
	return c.CountDocuments(ctx, bson.M{"videoId": id, "invalidFlag": false})
}
