package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Browser clients require an exactly representable integer for KVID.
const maxVideoID int64 = 1<<53 - 1

func reservedVideoID(id int64) bool {
	switch id {
	case 9, 42, 233, 404, 2233, 10388, 10492, 114514:
		return true
	}
	return false
}

type VideoIDs struct{ DB Database }

// AllocateVideoID follows the historical reserved KVID list within the
// caller's transaction and never silently creates a missing video counter.
func (s VideoIDs) AllocateVideoID(ctx context.Context) (int64, error) {
	collection := dbconn.Database(s.DB).Collection("sequence-values")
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
		if id < 1 || id > maxVideoID {
			return 0, publication.ErrVideoID
		}
		if !reservedVideoID(id) {
			return id, nil
		}
	}
}
