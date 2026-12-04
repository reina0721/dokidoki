package persistence

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type VideoIDs struct{ DB Database }

// AllocateVideoID follows the historical reserved KVID list within the
// caller's transaction and never silently creates a missing video counter.
func (s VideoIDs) AllocateVideoID(ctx context.Context) (int64, error) {
	collection := s.DB.Database().Collection("sequence-values")
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	for {
		var next struct {
			VideoID int64 `bson:"sequenceValue"`
		}
		err := collection.FindOneAndUpdate(ctx, bson.M{"_id": "video"}, bson.M{"$inc": bson.M{"sequenceValue": 1}}, opts).Decode(&next)
		if err != nil {
			return 0, err
		}
		id := next.VideoID
		if id < 1 || id > api.MaxVideoNumber {
			return 0, publication.ErrVideoID
		}
		if api.AllocatableVideoNumber(id) {
			return id, nil
		}
	}
}
