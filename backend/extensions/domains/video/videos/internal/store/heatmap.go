package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/heatmap"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type heatmapDoc struct {
	VideoUUID    string  `bson:"videoUuid"`
	PartID       int     `bson:"partId"`
	Buckets      []int64 `bson:"buckets"`
	TotalSamples int64   `bson:"totalSamples"`
	UpdatedAt    int64   `bson:"updatedAt"`
}

type HeatmapStore struct {
	DB docconn.Connection
}

func (s HeatmapStore) FlushHeatmap(ctx context.Context, deltas map[heatmap.Key][heatmap.BucketCount]int64, now int64) error {
	if len(deltas) == 0 {
		return nil
	}
	db := docconn.Database(s.DB)
	if db == nil {
		return errors.New("videos database unavailable")
	}
	col := db.Collection("video-heatmaps", options.Collection().SetReadPreference(readpref.Primary()))
	zeroBuckets := make([]int64, heatmap.BucketCount)
	initModels := make([]mongo.WriteModel, 0, len(deltas))
	incModels := make([]mongo.WriteModel, 0, len(deltas))
	for k, arr := range deltas {
		if k.VideoUUID == "" || k.PartID <= 0 {
			continue
		}
		inc := bson.M{}
		var total int64
		for i := 0; i < heatmap.BucketCount; i++ {
			if arr[i] > 0 {
				inc["buckets."+strconv.Itoa(i)] = arr[i]
				total += arr[i]
			}
		}
		if total <= 0 {
			continue
		}
		inc["totalSamples"] = total
		filter := bson.M{"videoUuid": k.VideoUUID, "partId": k.PartID}
		initModels = append(initModels, mongo.NewUpdateOneModel().
			SetFilter(filter).
			SetUpdate(bson.M{"$setOnInsert": bson.M{
				"videoUuid":    k.VideoUUID,
				"partId":       k.PartID,
				"buckets":      zeroBuckets,
				"totalSamples": int64(0),
				"updatedAt":    now,
			}}).
			SetUpsert(true))
		incModels = append(incModels, mongo.NewUpdateOneModel().
			SetFilter(filter).
			SetUpdate(bson.M{
				"$inc": inc,
				"$set": bson.M{"updatedAt": now},
			}))
	}
	if len(incModels) == 0 {
		return nil
	}
	// Step 1 ensures every document exists with a 100-element BSON array before indexed $inc.
	if _, err := col.BulkWrite(ctx, initModels, options.BulkWrite().SetOrdered(false)); err != nil && !mongo.IsDuplicateKeyError(err) {
		return err
	}
	_, err := col.BulkWrite(ctx, incModels, options.BulkWrite().SetOrdered(false))
	return err
}

func (s HeatmapStore) GetHeatmap(ctx context.Context, videoUUID string, partID int) (heatmap.RecordData, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return heatmap.RecordData{}, errors.New("videos database unavailable")
	}
	var doc heatmapDoc
	err := db.Collection("video-heatmaps", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		FindOne(ctx, bson.M{"videoUuid": videoUUID, "partId": partID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return heatmap.RecordData{}, nil
	}
	if err != nil {
		return heatmap.RecordData{}, err
	}
	var out heatmap.RecordData
	for i := 0; i < len(doc.Buckets) && i < heatmap.BucketCount; i++ {
		out.Buckets[i] = doc.Buckets[i]
	}
	out.TotalSamples = doc.TotalSamples
	out.UpdatedAt = doc.UpdatedAt
	return out, nil
}
