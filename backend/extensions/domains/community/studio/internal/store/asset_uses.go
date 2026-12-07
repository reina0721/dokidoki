package store

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AssetReader scans studio-owned media references (drafts, cover experiments,
// watermark images, DMCA evidence attachments, and exported reports) for assets.uses@1.
type AssetReader struct {
	Database docconn.Connection
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.studio.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if err := r.scanDrafts(ctx, limit, emit); err != nil {
			return err
		}
		if err := r.scanCoverExperiments(ctx, limit, emit); err != nil {
			return err
		}
		if err := r.scanWatermarks(ctx, limit, emit); err != nil {
			return err
		}
		if err := r.scanDMCAAttachments(ctx, limit, emit); err != nil {
			return err
		}
		return r.scanReportExports(ctx, limit, emit)
	})
}

func (r AssetReader) scanDrafts(ctx context.Context, limit int, emit func(media.Use) error) error {
	db := docconn.Database(r.Database)
	if db == nil {
		return nil
	}
	cur, err := db.Collection(colDrafts).Find(
		ctx,
		bson.M{},
		options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetBatchSize(int32(limit)).
			SetProjection(bson.M{"draftId": 1, "coverAssetKey": 1, "mediaKeys": 1}),
	)
	if err != nil {
		return err
	}
	defer func() {
		// Cursor close failure after inventory scan does not invalidate emitted entries.
		_ = cur.Close(ctx)
	}()
	for cur.Next(ctx) {
		var row struct {
			DraftID       string   `bson:"draftId"`
			CoverAssetKey string   `bson:"coverAssetKey"`
			MediaKeys     []string `bson:"mediaKeys"`
		}
		if err := cur.Decode(&row); err != nil {
			return err
		}
		if row.DraftID == "" {
			continue
		}
		entity := "studio-draft/" + row.DraftID
		if row.CoverAssetKey != "" {
			if err := emit(media.Use{Entity: entity, Slot: "cover", Fingerprint: media.Fingerprint(row.CoverAssetKey)}); err != nil {
				return err
			}
		}
		for i, k := range row.MediaKeys {
			if k == "" {
				continue
			}
			if err := emit(media.Use{Entity: entity, Slot: "media/" + strconv.Itoa(i), Fingerprint: media.Fingerprint(k)}); err != nil {
				return err
			}
		}
	}
	return cur.Err()
}

func (r AssetReader) scanCoverExperiments(ctx context.Context, limit int, emit func(media.Use) error) error {
	db := docconn.Database(r.Database)
	if db == nil {
		return nil
	}
	cur, err := db.Collection(colCoverExperiments).Find(
		ctx,
		bson.M{},
		options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetBatchSize(int32(limit)).
			SetProjection(bson.M{"experimentId": 1, "variantACoverKey": 1, "variantBCoverKey": 1}),
	)
	if err != nil {
		return err
	}
	defer func() {
		// Cursor close failure after scanning experiments does not invalidate emitted entries.
		_ = cur.Close(ctx)
	}()
	for cur.Next(ctx) {
		var row struct {
			ExperimentID string `bson:"experimentId"`
			CovA         string `bson:"variantACoverKey"`
			CovB         string `bson:"variantBCoverKey"`
		}
		if err := cur.Decode(&row); err != nil {
			return err
		}
		if row.ExperimentID == "" {
			continue
		}
		entity := "studio-cover-exp/" + row.ExperimentID
		if row.CovA != "" {
			if err := emit(media.Use{Entity: entity, Slot: "variant-a", Fingerprint: media.Fingerprint(row.CovA)}); err != nil {
				return err
			}
		}
		if row.CovB != "" {
			if err := emit(media.Use{Entity: entity, Slot: "variant-b", Fingerprint: media.Fingerprint(row.CovB)}); err != nil {
				return err
			}
		}
	}
	return cur.Err()
}

func (r AssetReader) scanWatermarks(ctx context.Context, limit int, emit func(media.Use) error) error {
	db := docconn.Database(r.Database)
	if db == nil {
		return nil
	}
	cur, err := db.Collection(colWatermarkTemplates).Find(
		ctx,
		bson.M{"imageAssetKey": bson.M{"$ne": ""}},
		options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetBatchSize(int32(limit)).
			SetProjection(bson.M{"authorAccountId": 1, "imageAssetKey": 1}),
	)
	if err != nil {
		return err
	}
	defer func() {
		// Cursor close failure after scanning watermarks does not invalidate emitted entries.
		_ = cur.Close(ctx)
	}()
	for cur.Next(ctx) {
		var row struct {
			AuthorAccountID string `bson:"authorAccountId"`
			ImageAssetKey   string `bson:"imageAssetKey"`
		}
		if err := cur.Decode(&row); err != nil {
			return err
		}
		if row.AuthorAccountID == "" || row.ImageAssetKey == "" {
			continue
		}
		if err := emit(media.Use{
			Entity:      "studio-watermark/" + row.AuthorAccountID,
			Slot:        "watermark-image",
			Fingerprint: media.Fingerprint(row.ImageAssetKey),
		}); err != nil {
			return err
		}
	}
	return cur.Err()
}

func (r AssetReader) scanDMCAAttachments(ctx context.Context, limit int, emit func(media.Use) error) error {
	db := docconn.Database(r.Database)
	if db == nil {
		return nil
	}
	cur, err := db.Collection(colDMCAClaims).Find(
		ctx,
		bson.M{},
		options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetBatchSize(int32(limit)).
			SetProjection(bson.M{"claimId": 1, "attachmentKeys": 1}),
	)
	if err != nil {
		return err
	}
	defer func() {
		// Cursor close failure after scanning DMCA attachments does not invalidate emitted entries.
		_ = cur.Close(ctx)
	}()
	for cur.Next(ctx) {
		var row struct {
			ClaimID        string   `bson:"claimId"`
			AttachmentKeys []string `bson:"attachmentKeys"`
		}
		if err := cur.Decode(&row); err != nil {
			return err
		}
		if row.ClaimID == "" {
			continue
		}
		entity := "studio-dmca/" + row.ClaimID
		for i, k := range row.AttachmentKeys {
			if k == "" {
				continue
			}
			if err := emit(media.Use{Entity: entity, Slot: "attachment/" + strconv.Itoa(i), Fingerprint: media.Fingerprint(k)}); err != nil {
				return err
			}
		}
	}
	return cur.Err()
}

func (r AssetReader) scanReportExports(ctx context.Context, limit int, emit func(media.Use) error) error {
	db := docconn.Database(r.Database)
	if db == nil {
		return nil
	}
	cur, err := db.Collection(colReportExports).Find(
		ctx,
		bson.M{"objectKey": bson.M{"$ne": ""}},
		options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetBatchSize(int32(limit)).
			SetProjection(bson.M{"exportId": 1, "objectKey": 1}),
	)
	if err != nil {
		return err
	}
	defer func() {
		// Cursor close failure after scanning report exports does not invalidate emitted entries.
		_ = cur.Close(ctx)
	}()
	for cur.Next(ctx) {
		var row struct {
			ExportID  string `bson:"exportId"`
			ObjectKey string `bson:"objectKey"`
		}
		if err := cur.Decode(&row); err != nil {
			return err
		}
		if row.ExportID == "" || row.ObjectKey == "" {
			continue
		}
		if err := emit(media.Use{
			Entity:      "studio-report/" + row.ExportID,
			Slot:        "report",
			Fingerprint: media.Fingerprint(row.ObjectKey),
		}); err != nil {
			return err
		}
	}
	return cur.Err()
}
