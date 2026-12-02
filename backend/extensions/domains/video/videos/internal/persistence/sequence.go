package persistence

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Browser clients require an exactly representable integer for KVID.
const maxVideoID int64 = 1<<53 - 1

func nextVideoID(ctx context.Context, db *mongo.Database, seq Sequence) (int64, error) {
	for {
		id, err := seq.AdvanceSequence(ctx, db, "video", bson.M{"$inc": bson.M{"sequenceValue": 1}}, false)
		if err != nil {
			return 0, err
		}
		if id < 1 || id > maxVideoID {
			return 0, publication.ErrVideoID
		}
		switch id {
		case 9, 42, 233, 404, 2233, 10388, 10492, 114514:
			continue
		}
		return id, nil
	}
}
