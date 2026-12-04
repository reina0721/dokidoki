package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type SenderFacts struct {
	Database Source
}

func (p SenderFacts) CommentSender(ctx context.Context, uid int64) (map[string]any, error) {
	row, err := oneProfile((dbconn.Adapters{}).Documents(dbconn.Database(p.Database), "user-infos").FindOne(ctx, bson.M{"uid": uid}, options.FindOne().SetProjection(profileProjection("username userNickname avatar userBannerImage signature gender"))))
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(row))
	for key := range row {
		out[key] = projectValue(row, key)
	}
	return out, nil
}

func (p SenderFacts) HasUploader(ctx context.Context, uuid string) (bool, error) {
	err := dbconn.Database(p.Database).Collection("user-infos").FindOne(ctx, bson.M{"UUID": uuid}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}
