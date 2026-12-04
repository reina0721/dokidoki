package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Authors struct {
	DB dbconn.Connection
}

func (s Authors) PostingAuthor(ctx context.Context, videoID float64) (string, error) {
	var video struct {
		Author string `bson:"uploaderUUID"`
	}
	err := dbconn.Database(s.DB).Collection("videos").FindOne(ctx, bson.M{"videoId": videoID}, options.FindOne().SetProjection(bson.M{"uploaderUUID": 1})).Decode(&video)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", api.ErrNotFound
	}
	return video.Author, err
}
