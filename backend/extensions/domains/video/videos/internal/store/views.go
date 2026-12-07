package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type ViewFlusher struct {
	DB docconn.Connection
}

func (f ViewFlusher) FlushDeltas(ctx context.Context, deltas map[string]int64) error {
	if len(deltas) == 0 {
		return nil
	}
	db := docconn.Database(f.DB)
	if db == nil {
		return errors.New("videos database unavailable")
	}
	models := make([]mongo.WriteModel, 0, len(deltas))
	for videoUUID, delta := range deltas {
		if videoUUID == "" || delta <= 0 {
			continue
		}
		models = append(models, mongo.NewUpdateOneModel().
			SetFilter(bson.M{"videoUuid": videoUUID}).
			SetUpdate(bson.M{"$inc": bson.M{"watchedCount": delta}}))
	}
	if len(models) == 0 {
		return nil
	}
	_, err := db.Collection("videos", options.Collection().SetReadPreference(readpref.Primary())).
		BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	return err
}
