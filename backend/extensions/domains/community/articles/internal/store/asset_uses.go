package store

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AssetReader scans article covers, inline article images, and anthology covers for assets.uses@1.
type AssetReader struct {
	Database docconn.Connection
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.articles.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		for _, colName := range []string{articlesCollection, removedArticlesCollection} {
			if err := r.scanArticles(ctx, colName, limit, emit); err != nil {
				return err
			}
		}
		return r.scanAnthologies(ctx, limit, emit)
	})
}

func (r AssetReader) scanArticles(ctx context.Context, colName string, limit int, emit func(media.Use) error) error {
	cursor, err := docconn.Database(r.Database).Collection(colName).Find(
		ctx,
		bson.M{},
		options.Find().
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetBatchSize(int32(limit)).
			SetProjection(bson.M{"articleId": 1, "cover": 1, "imageKeys": 1, "astBlocks.imageKey": 1}),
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
			ArticleID string   `bson:"articleId"`
			Cover     string   `bson:"cover"`
			ImageKeys []string `bson:"imageKeys"`
			ASTBlocks []struct {
				ImageKey string `bson:"imageKey"`
			} `bson:"astBlocks"`
		}
		if err := cursor.Decode(&row); err != nil {
			return err
		}
		if row.ArticleID == "" {
			continue
		}
		entity := "article/" + row.ArticleID
		if row.Cover != "" {
			if err := emit(media.Use{Entity: entity, Slot: "cover", Fingerprint: media.Fingerprint(row.Cover)}); err != nil {
				return err
			}
		}
		seen := make(map[string]struct{}, len(row.ImageKeys)+len(row.ASTBlocks))
		idx := 0
		for _, key := range row.ImageKeys {
			if key == "" {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			if err := emit(media.Use{Entity: entity, Slot: "image/" + strconv.Itoa(idx), Fingerprint: media.Fingerprint(key)}); err != nil {
				return err
			}
			idx++
		}
		for _, blk := range row.ASTBlocks {
			if blk.ImageKey == "" {
				continue
			}
			if _, dup := seen[blk.ImageKey]; dup {
				continue
			}
			seen[blk.ImageKey] = struct{}{}
			if err := emit(media.Use{Entity: entity, Slot: "image/" + strconv.Itoa(idx), Fingerprint: media.Fingerprint(blk.ImageKey)}); err != nil {
				return err
			}
			idx++
		}
	}
	return cursor.Err()
}

func (r AssetReader) scanAnthologies(ctx context.Context, limit int, emit func(media.Use) error) error {
	cursor, err := docconn.Database(r.Database).Collection(anthologiesCollection).Find(
		ctx,
		bson.M{"cover": bson.M{"$ne": ""}},
		options.Find().
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetBatchSize(int32(limit)).
			SetProjection(bson.M{"anthologyId": 1, "cover": 1}),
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
			AnthologyID string `bson:"anthologyId"`
			Cover       string `bson:"cover"`
		}
		if err := cursor.Decode(&row); err != nil {
			return err
		}
		if row.AnthologyID == "" || row.Cover == "" {
			continue
		}
		if err := emit(media.Use{
			Entity:      "anthology/" + row.AnthologyID,
			Slot:        "cover",
			Fingerprint: media.Fingerprint(row.Cover),
		}); err != nil {
			return err
		}
	}
	return cursor.Err()
}
