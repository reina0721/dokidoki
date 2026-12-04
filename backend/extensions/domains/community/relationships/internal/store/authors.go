package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (f *Feed) IsFollowing(ctx context.Context, viewer, target string) (bool, error) {
	n, err := dbconn.Database(f.DB).Collection("followings").CountDocuments(ctx, bson.M{"followerUuid": viewer, "followingUuid": target}, options.Count().SetLimit(2))
	return n == 1, err
}
func (f *Feed) FollowingAuthors(ctx context.Context, owner string) ([]string, error) {
	cur, err := f.primary("followings").Find(ctx, bson.M{"followerUuid": owner}, options.Find().SetProjection(bson.M{"followingUuid": 1, "_id": 0}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var authors []string
	for cur.Next(ctx) {
		var row struct {
			UUID string `bson:"followingUuid"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		if row.UUID != "" {
			authors = append(authors, row.UUID)
		}
	}
	return authors, cur.Err()
}
