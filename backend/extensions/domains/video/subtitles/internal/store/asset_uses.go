package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AssetReader scans video-subtitles and video-subtitle-submissions for the assets.uses@1 inventory slot.
type AssetReader struct {
	Database docconn.Connection
}

func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if err := r.scanSubtitles(ctx, limit, emit); err != nil {
			return err
		}
		return r.scanSubmissions(ctx, limit, emit)
	})
}

func (r AssetReader) scanSubtitles(ctx context.Context, limit int, emit func(media.Use) error) error {
	db := docconn.Database(r.Database)
	if db == nil {
		return nil
	}
	cur, err := db.Collection(collectionSubtitles).Find(
		ctx,
		bson.M{},
		options.Find().
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetProjection(bson.M{"subtitleId": 1, "rawObjectKey": 1, "vttObjectKey": 1}).
			SetBatchSize(int32(limit)),
	)
	if err != nil {
		return err
	}
	defer func() {
		_ = cur.Close(ctx) // Inventory cursor drained or errored; close error cannot alter emitted uses.
	}()
	for cur.Next(ctx) {
		var row struct {
			SubtitleID   string `bson:"subtitleId"`
			RawObjectKey string `bson:"rawObjectKey"`
			VTTObjectKey string `bson:"vttObjectKey"`
		}
		if err := cur.Decode(&row); err != nil {
			return err
		}
		entity := "subtitle/" + row.SubtitleID
		if row.RawObjectKey != "" {
			if err := emit(media.Use{Entity: entity, Slot: "raw", Fingerprint: media.Fingerprint(row.RawObjectKey)}); err != nil {
				return err
			}
		}
		if row.VTTObjectKey != "" && row.VTTObjectKey != row.RawObjectKey {
			if err := emit(media.Use{Entity: entity, Slot: "vtt", Fingerprint: media.Fingerprint(row.VTTObjectKey)}); err != nil {
				return err
			}
		}
	}
	return cur.Err()
}

func (r AssetReader) scanSubmissions(ctx context.Context, limit int, emit func(media.Use) error) error {
	db := docconn.Database(r.Database)
	if db == nil {
		return nil
	}
	cur, err := db.Collection(collectionSubmissions).Find(
		ctx,
		bson.M{"status": bson.M{"$in": bson.A{"pending", "approved"}}},
		options.Find().
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetProjection(bson.M{"submissionId": 1, "rawObjectKey": 1, "vttObjectKey": 1}).
			SetBatchSize(int32(limit)),
	)
	if err != nil {
		return err
	}
	defer func() {
		_ = cur.Close(ctx) // Inventory cursor drained or errored; close error cannot alter emitted uses.
	}()
	for cur.Next(ctx) {
		var row struct {
			SubmissionID string `bson:"submissionId"`
			RawObjectKey string `bson:"rawObjectKey"`
			VTTObjectKey string `bson:"vttObjectKey"`
		}
		if err := cur.Decode(&row); err != nil {
			return err
		}
		entity := "subtitle-submission/" + row.SubmissionID
		if row.RawObjectKey != "" {
			if err := emit(media.Use{Entity: entity, Slot: "raw", Fingerprint: media.Fingerprint(row.RawObjectKey)}); err != nil {
				return err
			}
		}
		if row.VTTObjectKey != "" && row.VTTObjectKey != row.RawObjectKey {
			if err := emit(media.Use{Entity: entity, Slot: "vtt", Fingerprint: media.Fingerprint(row.VTTObjectKey)}); err != nil {
				return err
			}
		}
	}
	return cur.Err()
}
