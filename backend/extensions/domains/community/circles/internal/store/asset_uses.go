package store

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AssetReader scans circle icons, circle banners, and post media keys for assets.uses@1.
type AssetReader struct {
	Database docconn.Connection
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.circles.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if err := r.scanCircles(ctx, limit, emit); err != nil {
			return err
		}
		for _, colName := range []string{circlePostsCollection, removedPostsCollection} {
			if err := r.scanPosts(ctx, colName, limit, emit); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r AssetReader) scanCircles(ctx context.Context, limit int, emit func(media.Use) error) error {
	cursor, err := docconn.Database(r.Database).Collection(circlesCollection).Find(
		ctx,
		bson.M{},
		options.Find().
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetBatchSize(int32(limit)).
			SetProjection(bson.M{"circleId": 1, "icon": 1, "banner": 1}),
	)
	if err != nil {
		return err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate already emitted inventory entries.
		_ = cursor.Close(ctx)
	}()

	for cursor.Next(ctx) {
		var row struct {
			CircleID string `bson:"circleId"`
			Icon     string `bson:"icon"`
			Banner   string `bson:"banner"`
		}
		if err := cursor.Decode(&row); err != nil {
			return err
		}
		if row.CircleID == "" {
			continue
		}
		entity := "circle/" + row.CircleID
		if row.Icon != "" {
			if err := emit(media.Use{Entity: entity, Slot: "icon", Fingerprint: media.Fingerprint(row.Icon)}); err != nil {
				return err
			}
		}
		if row.Banner != "" {
			if err := emit(media.Use{Entity: entity, Slot: "banner", Fingerprint: media.Fingerprint(row.Banner)}); err != nil {
				return err
			}
		}
	}
	return cursor.Err()
}

func (r AssetReader) scanPosts(ctx context.Context, colName string, limit int, emit func(media.Use) error) error {
	cursor, err := docconn.Database(r.Database).Collection(colName).Find(
		ctx,
		bson.M{},
		options.Find().
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetBatchSize(int32(limit)).
			SetProjection(bson.M{"postId": 1, "mediaKeys": 1}),
	)
	if err != nil {
		return err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate already emitted inventory entries.
		_ = cursor.Close(ctx)
	}()

	for cursor.Next(ctx) {
		var row struct {
			PostID    string   `bson:"postId"`
			MediaKeys []string `bson:"mediaKeys"`
		}
		if err := cursor.Decode(&row); err != nil {
			return err
		}
		if row.PostID == "" {
			continue
		}
		entity := "circle-post/" + row.PostID
		seen := make(map[string]struct{}, len(row.MediaKeys))
		idx := 0
		for _, key := range row.MediaKeys {
			if key == "" {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			if err := emit(media.Use{Entity: entity, Slot: "media/" + strconv.Itoa(idx), Fingerprint: media.Fingerprint(key)}); err != nil {
				return err
			}
			idx++
		}
	}
	return cursor.Err()
}
