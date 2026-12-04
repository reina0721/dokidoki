package store

import (
	"context"
	"errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (f *Feed) AnyFollowing(ctx context.Context, viewer, target string) (bool, error) {
	err := f.primary("followings").FindOne(ctx, bson.M{"followerUuid": viewer, "followingUuid": target}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}
