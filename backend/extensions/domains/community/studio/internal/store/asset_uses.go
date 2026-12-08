package store

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans studio-owned media references (drafts, cover experiments,
// watermark images, DMCA evidence attachments, and exported reports) for assets.uses@1.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.studio.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if err := r.scanDrafts(ctx, emit); err != nil {
			return err
		}
		if err := r.scanCoverExperiments(ctx, emit); err != nil {
			return err
		}
		if err := r.scanWatermarks(ctx, emit); err != nil {
			return err
		}
		if err := r.scanDMCAAttachments(ctx, emit); err != nil {
			return err
		}
		return r.scanReportExports(ctx, emit)
	})
}

func (r AssetReader) scanDrafts(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return nil
	}
	var rows []struct {
		DraftID       string   `store:"draftId"`
		CoverAssetKey string   `store:"coverAssetKey"`
		MediaKeys     []string `store:"mediaKeys"`
	}
	if err := r.Store.Collection(colDrafts).Find(ctx, datastore.All(), datastore.FindOptions{
		Sort:       []datastore.SortField{datastore.Asc("_id")},
		Projection: []string{"draftId", "coverAssetKey", "mediaKeys"},
	}, &rows); err != nil {
		return err
	}
	for _, row := range rows {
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
	return nil
}

func (r AssetReader) scanCoverExperiments(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return nil
	}
	var rows []struct {
		ExperimentID string `store:"experimentId"`
		CovA         string `store:"variantACoverKey"`
		CovB         string `store:"variantBCoverKey"`
	}
	if err := r.Store.Collection(colCoverExperiments).Find(ctx, datastore.All(), datastore.FindOptions{
		Sort:       []datastore.SortField{datastore.Asc("_id")},
		Projection: []string{"experimentId", "variantACoverKey", "variantBCoverKey"},
	}, &rows); err != nil {
		return err
	}
	for _, row := range rows {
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
	return nil
}

func (r AssetReader) scanWatermarks(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return nil
	}
	var rows []struct {
		AuthorAccountID string `store:"authorAccountId"`
		ImageAssetKey   string `store:"imageAssetKey"`
	}
	if err := r.Store.Collection(colWatermarkTemplates).Find(ctx, datastore.Gt("imageAssetKey", ""), datastore.FindOptions{
		Sort:       []datastore.SortField{datastore.Asc("_id")},
		Projection: []string{"authorAccountId", "imageAssetKey"},
	}, &rows); err != nil {
		return err
	}
	for _, row := range rows {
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
	return nil
}

func (r AssetReader) scanDMCAAttachments(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return nil
	}
	var rows []struct {
		ClaimID        string   `store:"claimId"`
		AttachmentKeys []string `store:"attachmentKeys"`
	}
	if err := r.Store.Collection(colDMCAClaims).Find(ctx, datastore.All(), datastore.FindOptions{
		Sort:       []datastore.SortField{datastore.Asc("_id")},
		Projection: []string{"claimId", "attachmentKeys"},
	}, &rows); err != nil {
		return err
	}
	for _, row := range rows {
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
	return nil
}

func (r AssetReader) scanReportExports(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return nil
	}
	var rows []struct {
		ExportID  string `store:"exportId"`
		ObjectKey string `store:"objectKey"`
	}
	if err := r.Store.Collection(colReportExports).Find(ctx, datastore.Gt("objectKey", ""), datastore.FindOptions{
		Sort:       []datastore.SortField{datastore.Asc("_id")},
		Projection: []string{"exportId", "objectKey"},
	}, &rows); err != nil {
		return err
	}
	for _, row := range rows {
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
	return nil
}
