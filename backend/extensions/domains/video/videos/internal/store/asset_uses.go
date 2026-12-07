package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type AssetReader struct{ Database Database }

func (s AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		for _, name := range []string{"videos", "removed-videos"} {
			if err := s.scanAssetSlots(ctx, name, limit, emit); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s AssetReader) scanAssetSlots(ctx context.Context, name string, limit int, emit func(media.Use) error) error {
	// Unwind on the database. A large historical video spans multiple wire batches.
	// Preserve the original array offset even when a part has an empty locator.
	cursor, err := docconn.Database(s.Database).Collection(name).Aggregate(ctx, bson.A{
		bson.M{"$sort": bson.D{{Key: "_id", Value: 1}}},
		bson.M{"$project": bson.M{"videoUuid": 1, "videoId": 1, "image": 1, "parts": bson.M{"$cond": bson.A{bson.M{"$isArray": "$videoPart"}, "$videoPart", bson.A{}}}}},
		bson.M{"$unwind": bson.M{"path": "$parts", "includeArrayIndex": "partIndex", "preserveNullAndEmptyArrays": true}},
		bson.M{"$project": bson.M{"videoUuid": 1, "videoId": 1, "image": 1, "partIndex": 1, "link": "$parts.link"}},
	}, options.Aggregate().SetBatchSize(int32(limit)))
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var row struct {
			UUID  string `bson:"videoUuid"`
			ID    int64  `bson:"videoId"`
			Image string `bson:"image"`
			Index *int64 `bson:"partIndex"`
			Link  string `bson:"link"`
		}
		if err := cursor.Decode(&row); err != nil {
			return err
		}
		entity := "video/" + row.UUID
		if row.UUID == "" {
			entity = "video/" + strconv.FormatInt(row.ID, 10)
		}
		if row.Image != "" && (row.Index == nil || *row.Index == 0) {
			if err := emit(media.Use{Entity: entity, Slot: "cover", Fingerprint: media.Fingerprint(row.Image)}); err != nil {
				return err
			}
		}
		if row.Link != "" {
			if row.Index == nil || *row.Index < 0 {
				return errors.New("invalid media inventory part position")
			}
			if err := emit(media.Use{Entity: entity, Slot: "part/" + strconv.FormatInt(*row.Index, 10), Fingerprint: media.Fingerprint(row.Link)}); err != nil {
				return err
			}
		}
	}
	return cursor.Err()
}
