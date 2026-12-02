package persistence

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Browser clients require an exactly representable integer for KVID.
const maxVideoID int64 = 1<<53 - 1

func nextVideoID(ctx context.Context, db *mongo.Database) (int64, error) {
	for {
		var seq struct {
			ID int64 `bson:"sequenceValue"`
		}
		err := db.Collection("sequence-values").FindOneAndUpdate(ctx, bson.M{"_id": "video"}, bson.M{"$inc": bson.M{"sequenceValue": 1}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&seq)
		if err != nil {
			return 0, err
		}
		if seq.ID < 1 || seq.ID > maxVideoID {
			return 0, publication.ErrVideoID
		}
		switch seq.ID {
		case 9, 42, 233, 404, 2233, 10388, 10492, 114514:
			continue
		}
		return seq.ID, nil
	}
}
