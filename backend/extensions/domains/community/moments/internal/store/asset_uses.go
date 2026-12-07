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

// AssetReader implements contracts/infra/media.Reader for assets.uses@1,
// scanning all image and motion-video slots across community-moments and removed-moments.
type AssetReader struct {
	Database docconn.Connection
}

func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		for _, colName := range []string{colMoments, colRemovedMoments} {
			if err := r.scanCollection(ctx, colName, limit, emit); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r AssetReader) scanCollection(ctx context.Context, colName string, limit int, emit func(media.Use) error) error {
	db := docconn.Database(r.Database)
	if db == nil {
		return errors.New("moments database unavailable")
	}
	cur, err := db.Collection(colName).Find(
		ctx,
		bson.M{"media.0": bson.M{"$exists": true}},
		options.Find().
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetProjection(bson.M{"momentId": 1, "media.imageKey": 1, "media.motionVideoKey": 1}).
			SetBatchSize(int32(limit)),
	)
	if err != nil {
		return err
	}
	defer func() {
		_ = cur.Close(ctx) // Closing exhausted or errored cursor releases server cursor resources.
	}()
	for cur.Next(ctx) {
		var row struct {
			MomentID string `bson:"momentId"`
			Media    []struct {
				ImageKey       string `bson:"imageKey"`
				MotionVideoKey string `bson:"motionVideoKey"`
			} `bson:"media"`
		}
		if err := cur.Decode(&row); err != nil {
			return err
		}
		if row.MomentID == "" {
			continue
		}
		entity := "moment/" + row.MomentID
		for i, m := range row.Media {
			idx := strconv.Itoa(i)
			if m.ImageKey != "" {
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        "media/" + idx + "/image",
					Fingerprint: media.Fingerprint(m.ImageKey),
				}); err != nil {
					return err
				}
			}
			if m.MotionVideoKey != "" {
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        "media/" + idx + "/motion",
					Fingerprint: media.Fingerprint(m.MotionVideoKey),
				}); err != nil {
					return err
				}
			}
		}
	}
	return cur.Err()
}
