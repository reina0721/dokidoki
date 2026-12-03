package persistence

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Authors struct {
	DB interface{ Database() *mongo.Database }
}

func (s Authors) PostingAuthor(ctx context.Context, videoID float64) (string, error) {
	var video struct {
		Author string `bson:"uploaderUUID"`
	}
	err := s.DB.Database().Collection("videos").FindOne(ctx, bson.M{"videoId": videoID}, options.FindOne().SetProjection(bson.M{"uploaderUUID": 1})).Decode(&video)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", api.ErrNotFound
	}
	return video.Author, err
}
