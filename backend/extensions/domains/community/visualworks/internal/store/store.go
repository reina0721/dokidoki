// Package store implements engine-agnostic datastore persistence for domains.visualworks.
package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/visibility"
)

// AssetReferences structurally matches assets.references@1.0.0.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// ImageVariantRecord aliases api.ImageVariantRecord.
type ImageVariantRecord = api.ImageVariantRecord

// AssetEXIF aliases api.AssetEXIF.
type AssetEXIF = api.AssetEXIF

// AssetExtendedMetadata aliases api.AssetExtendedMetadata.
type AssetExtendedMetadata = api.AssetExtendedMetadata

// AssetMetadataReader aliases api.AssetMetadataReader.
type AssetMetadataReader = api.AssetMetadataReader

// VisualWorkStore owns datastore persistence for visual-works, removed-visual-works, and manga-series.
type VisualWorkStore struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
	AssetMeta  AssetMetadataReader
	Visibility visibility.Checker
}

func (s *VisualWorkStore) requireStore() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("visualworks datastore unavailable")
	}
	return s.Store, nil
}

func (s *VisualWorkStore) nowMillis(override int64) int64 {
	if override > 0 {
		return override
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *VisualWorkStore) newID(nowMillis int64) (string, error) {
	return entropy.UUIDv7At(entropy.Reader(s.Random), time.UnixMilli(nowMillis))
}

func mapAssetRefError(err error) error {
	if err == nil {
		return nil
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "ownership") || strings.Contains(lower, "reservation") {
		return api.ErrAssetOwnershipMismatch
	}
	return err
}

func applyExtendedMetaToPage(p *workPageDoc, meta AssetExtendedMetadata) {
	if meta.Width > 0 && meta.Height > 0 {
		p.Width = meta.Width
		p.Height = meta.Height
	}
	if meta.BlurHash != "" {
		p.BlurHash = meta.BlurHash
	}
	if meta.Status != "" {
		p.ProcessingStatus = meta.Status
	}
	if len(meta.Variants) > 0 {
		vars := make([]imageVariantDoc, 0, len(meta.Variants))
		for _, v := range meta.Variants {
			vars = append(vars, imageVariantDoc{
				Preset: v.Preset,
				Format: v.Format,
				Width:  v.Width,
				Height: v.Height,
				Key:    v.Key,
				Bytes:  v.Bytes,
			})
		}
		p.Variants = vars
	}
	if meta.EXIF != nil {
		p.EXIF = &exifDoc{
			CameraMake:   meta.EXIF.Make,
			CameraModel:  meta.EXIF.Model,
			LensModel:    meta.EXIF.LensModel,
			FocalLength:  meta.EXIF.FocalLength,
			Aperture:     meta.EXIF.Aperture,
			ExposureTime: meta.EXIF.ExposureTime,
			ISO:          meta.EXIF.ISO,
			TakenAt:      meta.EXIF.TakenAt,
			Orientation:  meta.EXIF.Orientation,
			ColorSpace:   meta.EXIF.ColorSpace,
			HasGPS:       meta.EXIF.HasGPS,
			GPSScrubbed:  meta.EXIF.GPSScrubbed,
		}
	}
	if len(meta.DominantColors) > 0 {
		colors, primary := normalizeColors(meta.DominantColors)
		if len(colors) > 0 {
			p.DominantColors = colors
			p.PrimaryColorHex = primary
		}
	}
	if meta.EXIFScrubbed {
		p.EXIFScrubbed = true
	}
	if meta.ScrubbedKey != "" {
		p.ScrubbedKey = meta.ScrubbedKey
	}
}

func (s *VisualWorkStore) hydratePageDocs(ctx context.Context, pages []api.WorkPage, nowMillis int64) ([]workPageDoc, error) {
	docs := toWorkPageDocs(pages)
	keys := make([]string, 0, len(docs))
	for i := range docs {
		if strings.TrimSpace(docs[i].PageID) == "" {
			id, err := s.newID(nowMillis)
			if err != nil {
				return nil, err
			}
			docs[i].PageID = id
		}
		docs[i].PageOrder = i + 1
		if docs[i].AssetKey != "" {
			keys = append(keys, docs[i].AssetKey)
		}
	}
	if s.AssetMeta != nil && len(keys) > 0 {
		metaMap, err := s.AssetMeta.BatchExtendedMetadata(ctx, keys)
		if err == nil && len(metaMap) > 0 {
			for i := range docs {
				if m, ok := metaMap[docs[i].AssetKey]; ok {
					applyExtendedMetaToPage(&docs[i], m)
				}
			}
		}
	}
	return docs, nil
}

func (s *VisualWorkStore) attachWorkAssets(ctx context.Context, owner, kind, workID, coverKey string, pages []workPageDoc) ([]string, error) {
	if s.References == nil {
		return nil, nil
	}
	purpose := api.PurposeForKind(kind)
	entity := "visual_work/" + workID
	var attachedSlots []string
	rollback := func() {
		for _, slot := range attachedSlots {
			_ = s.References.Detach(ctx, owner, purpose, entity, slot) // Best-effort compensation on failed attach/insert.
		}
	}
	if coverKey != "" {
		if err := s.References.Attach(ctx, owner, purpose, entity, "cover", coverKey); err != nil {
			rollback()
			return nil, mapAssetRefError(err)
		}
		attachedSlots = append(attachedSlots, "cover")
	}
	for i, p := range pages {
		if p.AssetKey == "" {
			continue
		}
		slot := "page/" + strconv.Itoa(i)
		if err := s.References.Attach(ctx, owner, purpose, entity, slot, p.AssetKey); err != nil {
			rollback()
			return nil, mapAssetRefError(err)
		}
		attachedSlots = append(attachedSlots, slot)
	}
	return attachedSlots, nil
}

func (s *VisualWorkStore) detachWorkAssetSlots(ctx context.Context, owner, kind, workID string, slots []string) {
	if s.References == nil || len(slots) == 0 {
		return
	}
	purpose := api.PurposeForKind(kind)
	entity := "visual_work/" + workID
	for _, slot := range slots {
		_ = s.References.Detach(ctx, owner, purpose, entity, slot) // Best-effort compensating detach.
	}
}

func (s *VisualWorkStore) recomputeSeriesChapterCount(ctx context.Context, ds datastore.Store, seriesID string, now int64) error {
	if seriesID == "" {
		return nil
	}
	cnt, err := ds.Collection(colVisualWorks).Count(ctx, datastore.And(
		datastore.Eq("seriesId", seriesID),
		datastore.Eq("kind", api.KindManga),
		datastore.Eq("status", api.StatusPublished),
	))
	if err != nil {
		return err
	}
	_, err = ds.Collection(colMangaSeries).UpdateOne(
		ctx,
		datastore.Eq("seriesId", seriesID),
		datastore.NewMutation().Set("chapterCount", cnt).Set("updatedAt", now),
		false,
	)
	return err
}

func (s *VisualWorkStore) checkDuplicateChapter(ctx context.Context, ds datastore.Store, seriesID string, vol int, ch float64, excludeWorkID string) error {
	if seriesID == "" || ch <= 0 {
		return nil
	}
	parts := []datastore.Filter{
		datastore.Eq("seriesId", seriesID),
		datastore.Eq("kind", api.KindManga),
		datastore.Eq("volumeNumber", vol),
		datastore.Eq("chapterNumber", ch),
		datastore.Ne("status", api.StatusArchived),
	}
	if excludeWorkID != "" {
		parts = append(parts, datastore.Ne("workId", excludeWorkID))
	}
	cnt, err := ds.Collection(colVisualWorks).Count(ctx, datastore.And(parts...))
	if err != nil {
		return err
	}
	if cnt > 0 {
		return api.ErrDuplicateChapter
	}
	return nil
}

// CreateWork persists a new illustration portfolio, manga chapter, or photography set.
func (s *VisualWorkStore) CreateWork(ctx context.Context, in api.CreateWorkInput) (api.VisualWork, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.VisualWork{}, err
	}
	now := s.nowMillis(in.Now)
	workID, err := s.newID(now)
	if err != nil {
		return api.VisualWork{}, err
	}

	readingDir := in.ReadingDirection
	if in.Kind == api.KindManga && in.SeriesID != "" {
		var series mangaSeriesDoc
		err := ds.Collection(colMangaSeries).FindOne(ctx, datastore.Eq("seriesId", in.SeriesID), datastore.FindOneOptions{}, &series)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.VisualWork{}, api.ErrSeriesNotFound
		}
		if err != nil {
			return api.VisualWork{}, err
		}
		if series.AuthorAccountID != in.AuthorAccountID {
			return api.VisualWork{}, api.ErrForbidden
		}
		if readingDir == "" {
			readingDir = series.ReadingDirection
		}
		if err := s.checkDuplicateChapter(ctx, ds, in.SeriesID, in.VolumeNumber, in.ChapterNumber, ""); err != nil {
			return api.VisualWork{}, err
		}
	}

	pageDocs, err := s.hydratePageDocs(ctx, in.Pages, now)
	if err != nil {
		return api.VisualWork{}, err
	}
	coverKey := strings.TrimSpace(in.CoverKey)
	if coverKey == "" && len(pageDocs) > 0 {
		coverKey = pageDocs[0].AssetKey
	}
	workColors, primaryColor := aggregateWorkColors(pageDocs)

	status := in.Status
	if status == "" {
		status = api.StatusPublished
	}
	sensitivity := in.SensitivityRating
	if sensitivity == "" {
		sensitivity = api.SensitivityAllAges
	}
	aigc := in.AIGCDeclaration
	if aigc == "" {
		aigc = api.AIGCNone
	}
	visibilityMode := in.Visibility
	if visibilityMode == "" {
		visibilityMode = api.VisibilityPublic
	}
	downloadPolicy := in.DownloadPolicy
	if downloadPolicy == "" {
		downloadPolicy = api.DownloadPolicyInheritProfile
	}
	ageRating := in.AgeRating
	if ageRating == "" {
		ageRating = "all"
	}
	commentMode := in.CommentPolicy.Mode
	if commentMode == "" {
		commentMode = api.CommentPolicyOpen
	}

	var cdDoc *commercialDisclosureDoc
	if in.CommercialDisclosure != nil {
		cdDoc = &commercialDisclosureDoc{
			ContainsCommercialPromotion: in.CommercialDisclosure.ContainsCommercialPromotion,
			DisclosureLabel:             in.CommercialDisclosure.DisclosureLabel,
			BrandDealID:                 in.CommercialDisclosure.BrandDealID,
			BrandName:                   in.CommercialDisclosure.BrandName,
			Locked:                      in.CommercialDisclosure.Locked,
		}
	}
	var ipDoc *ipRegionDoc
	if in.IPRegion != nil && (in.IPRegion.CountryCode != "" || in.IPRegion.RegionName != "") {
		ipDoc = &ipRegionDoc{
			CountryCode: in.IPRegion.CountryCode,
			RegionName:  in.IPRegion.RegionName,
		}
	}

	doc := visualWorkDoc{
		WorkID:               workID,
		AuthorAccountID:      in.AuthorAccountID,
		AuthorUID:            in.AuthorUID,
		Kind:                 in.Kind,
		Title:                in.Title,
		Description:          in.Description,
		CoverKey:             coverKey,
		SeriesID:             in.SeriesID,
		VolumeNumber:         in.VolumeNumber,
		ChapterNumber:        in.ChapterNumber,
		ReadingDirection:     readingDir,
		Pages:                pageDocs,
		PageCount:            len(pageDocs),
		DominantColors:       workColors,
		PrimaryColorHex:      primaryColor,
		TagIDs:               slices.Clone(in.TagIDs),
		Topics:               slices.Clone(in.Topics),
		SensitivityRating:    sensitivity,
		SpoilerReason:        in.SpoilerReason,
		AIGCDeclaration:      aigc,
		AIGCModelNote:        in.AIGCModelNote,
		Visibility:           visibilityMode,
		RequiredTierID:       in.RequiredTierID,
		DownloadPolicy:       downloadPolicy,
		ScrubOriginalExif:    in.ScrubOriginalExif,
		CommercialDisclosure: cdDoc,
		CommentPolicy: commentPolicyDoc{
			Mode:          commentMode,
			MinFollowDays: in.CommentPolicy.MinFollowDays,
		},
		Status:            status,
		AgeRating:         ageRating,
		YouthPoolApproved: in.YouthPoolApproved,
		IPRegion:          ipDoc,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	// Attach asset references outside the visualworks DB transaction to respect single-leaf transaction sovereignty.
	attachedSlots, err := s.attachWorkAssets(ctx, in.AuthorAccountID, in.Kind, workID, coverKey, pageDocs)
	if err != nil {
		return api.VisualWork{}, err
	}

	err = ds.WithinTx(ctx, func(tx context.Context) error {
		if in.Kind == api.KindManga && in.SeriesID != "" {
			if err := s.checkDuplicateChapter(tx, ds, in.SeriesID, in.VolumeNumber, in.ChapterNumber, ""); err != nil {
				return err
			}
		}
		if err := ds.Collection(colVisualWorks).InsertOne(tx, doc); err != nil {
			return err
		}
		if in.Kind == api.KindManga && in.SeriesID != "" {
			if err := s.recomputeSeriesChapterCount(tx, ds, in.SeriesID, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.detachWorkAssetSlots(ctx, in.AuthorAccountID, in.Kind, workID, attachedSlots)
		return api.VisualWork{}, err
	}

	return toAPIWork(doc), nil
}

// GetWork fetches one visual work by workID.
func (s *VisualWorkStore) GetWork(ctx context.Context, workID string) (api.VisualWork, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.VisualWork{}, err
	}
	var doc visualWorkDoc
	err = ds.Collection(colVisualWorks).FindOne(ctx, datastore.Eq("workId", workID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.VisualWork{}, api.ErrNotFound
	}
	if err != nil {
		return api.VisualWork{}, err
	}
	return toAPIWork(doc), nil
}

// BatchGetWorks fetches multiple visual works by workIDs.
func (s *VisualWorkStore) BatchGetWorks(ctx context.Context, workIDs []string) (map[string]api.VisualWork, error) {
	out := make(map[string]api.VisualWork, len(workIDs))
	if len(workIDs) == 0 {
		return out, nil
	}
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	var rows []visualWorkDoc
	if err := ds.Collection(colVisualWorks).Find(ctx, datastore.In("workId", workIDs), datastore.FindOptions{}, &rows); err != nil {
		return nil, err
	}
	for _, doc := range rows {
		out[doc.WorkID] = toAPIWork(doc)
	}
	return out, nil
}

// UpdateWork updates mutable fields on an existing visual work owned by ActorAccountID.
func (s *VisualWorkStore) UpdateWork(ctx context.Context, in api.UpdateWorkInput) (api.VisualWork, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.VisualWork{}, err
	}
	now := s.nowMillis(in.Now)

	var existing visualWorkDoc
	err = ds.Collection(colVisualWorks).FindOne(ctx, datastore.Eq("workId", in.WorkID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.VisualWork{}, api.ErrNotFound
	}
	if err != nil {
		return api.VisualWork{}, err
	}
	if existing.AuthorAccountID != in.ActorAccountID {
		return api.VisualWork{}, api.ErrForbidden
	}
	if existing.Status == api.StatusArchived {
		return api.VisualWork{}, api.ErrInvalidState
	}

	updated := existing
	if in.Title != nil {
		updated.Title = *in.Title
	}
	if in.Description != nil {
		updated.Description = *in.Description
	}
	if in.CoverKey != nil {
		updated.CoverKey = strings.TrimSpace(*in.CoverKey)
	}
	oldSeriesID := existing.SeriesID
	if in.SeriesID != nil {
		updated.SeriesID = strings.TrimSpace(*in.SeriesID)
	}
	if in.VolumeNumber != nil {
		updated.VolumeNumber = *in.VolumeNumber
	}
	if in.ChapterNumber != nil {
		updated.ChapterNumber = *in.ChapterNumber
	}
	if in.ReadingDirection != nil {
		updated.ReadingDirection = *in.ReadingDirection
	}
	if updated.Kind == api.KindManga && updated.SeriesID != "" {
		var series mangaSeriesDoc
		sErr := ds.Collection(colMangaSeries).FindOne(ctx, datastore.Eq("seriesId", updated.SeriesID), datastore.FindOneOptions{}, &series)
		if errors.Is(sErr, datastore.ErrNotFound) {
			return api.VisualWork{}, api.ErrSeriesNotFound
		}
		if sErr != nil {
			return api.VisualWork{}, sErr
		}
		if series.AuthorAccountID != in.ActorAccountID {
			return api.VisualWork{}, api.ErrForbidden
		}
		if updated.ReadingDirection == "" {
			updated.ReadingDirection = series.ReadingDirection
		}
		if err := s.checkDuplicateChapter(ctx, ds, updated.SeriesID, updated.VolumeNumber, updated.ChapterNumber, updated.WorkID); err != nil {
			return api.VisualWork{}, err
		}
	}

	pagesChanged := false
	if in.Pages != nil {
		pageDocs, err := s.hydratePageDocs(ctx, *in.Pages, now)
		if err != nil {
			return api.VisualWork{}, err
		}
		updated.Pages = pageDocs
		updated.PageCount = len(pageDocs)
		updated.DominantColors, updated.PrimaryColorHex = aggregateWorkColors(pageDocs)
		pagesChanged = true
	}
	if updated.CoverKey == "" && len(updated.Pages) > 0 {
		updated.CoverKey = updated.Pages[0].AssetKey
	}
	if in.TagIDs != nil {
		updated.TagIDs = slices.Clone(*in.TagIDs)
	}
	if in.Topics != nil {
		updated.Topics = slices.Clone(*in.Topics)
	}
	if in.SensitivityRating != nil {
		updated.SensitivityRating = *in.SensitivityRating
	}
	if in.SpoilerReason != nil {
		updated.SpoilerReason = *in.SpoilerReason
	}
	if in.AIGCDeclaration != nil {
		updated.AIGCDeclaration = *in.AIGCDeclaration
	}
	if in.AIGCModelNote != nil {
		updated.AIGCModelNote = *in.AIGCModelNote
	}
	if in.Visibility != nil {
		updated.Visibility = *in.Visibility
	}
	if in.RequiredTierID != nil {
		updated.RequiredTierID = *in.RequiredTierID
	}
	if in.DownloadPolicy != nil {
		updated.DownloadPolicy = *in.DownloadPolicy
	}
	if in.ScrubOriginalExif != nil {
		updated.ScrubOriginalExif = *in.ScrubOriginalExif
	}
	if in.CommercialDisclosureSet {
		if in.CommercialDisclosure == nil {
			updated.CommercialDisclosure = nil
		} else {
			updated.CommercialDisclosure = &commercialDisclosureDoc{
				ContainsCommercialPromotion: in.CommercialDisclosure.ContainsCommercialPromotion,
				DisclosureLabel:             in.CommercialDisclosure.DisclosureLabel,
				BrandDealID:                 in.CommercialDisclosure.BrandDealID,
				BrandName:                   in.CommercialDisclosure.BrandName,
				Locked:                      in.CommercialDisclosure.Locked,
			}
		}
	}
	if in.CommentPolicy != nil {
		updated.CommentPolicy = commentPolicyDoc{
			Mode:          in.CommentPolicy.Mode,
			MinFollowDays: in.CommentPolicy.MinFollowDays,
		}
	}
	updated.UpdatedAt = now

	// Sync asset references outside our DB transaction when cover or pages changed.
	if s.References != nil && (pagesChanged || updated.CoverKey != existing.CoverKey) {
		purpose := api.PurposeForKind(updated.Kind)
		entity := "visual_work/" + updated.WorkID
		if updated.CoverKey != existing.CoverKey {
			if updated.CoverKey != "" {
				if err := s.References.Attach(ctx, updated.AuthorAccountID, purpose, entity, "cover", updated.CoverKey); err != nil {
					return api.VisualWork{}, mapAssetRefError(err)
				}
			} else if existing.CoverKey != "" {
				_ = s.References.Detach(ctx, updated.AuthorAccountID, purpose, entity, "cover") // Best-effort detach on cover removal.
			}
		}
		if pagesChanged {
			for i, p := range updated.Pages {
				if p.AssetKey != "" {
					if err := s.References.Attach(ctx, updated.AuthorAccountID, purpose, entity, "page/"+strconv.Itoa(i), p.AssetKey); err != nil {
						return api.VisualWork{}, mapAssetRefError(err)
					}
				}
			}
			for i := len(updated.Pages); i < len(existing.Pages); i++ {
				_ = s.References.Detach(ctx, updated.AuthorAccountID, purpose, entity, "page/"+strconv.Itoa(i)) // Best-effort detach of removed trailing page slots.
			}
		}
	}

	err = ds.WithinTx(ctx, func(tx context.Context) error {
		res, err := ds.Collection(colVisualWorks).ReplaceOne(tx, datastore.Eq("workId", updated.WorkID), updated, false)
		if err != nil {
			return err
		}
		if res.Matched == 0 {
			return api.ErrNotFound
		}
		if oldSeriesID != "" {
			if err := s.recomputeSeriesChapterCount(tx, ds, oldSeriesID, now); err != nil {
				return err
			}
		}
		if updated.SeriesID != "" && updated.SeriesID != oldSeriesID {
			if err := s.recomputeSeriesChapterCount(tx, ds, updated.SeriesID, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.VisualWork{}, err
	}
	return toAPIWork(updated), nil
}

// SyncPagesMetadata persists freshly hydrated EXIF, palette, variants, and scrubbed keys back to visual-works.
func (s *VisualWorkStore) SyncPagesMetadata(ctx context.Context, workID string, pages []api.WorkPage, dominantColors []string, primaryColorHex string, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	pageDocs := toWorkPageDocs(pages)
	if len(dominantColors) == 0 && primaryColorHex == "" {
		dominantColors, primaryColorHex = aggregateWorkColors(pageDocs)
	}
	_, err = ds.Collection(colVisualWorks).UpdateOne(
		ctx,
		datastore.Eq("workId", workID),
		datastore.NewMutation().
			Set("pages", pageDocs).
			Set("dominantColors", dominantColors).
			Set("primaryColorHex", primaryColorHex).
			Set("updatedAt", s.nowMillis(now)),
		false,
	)
	return err
}

// DeleteWork archives a visual work into removed-visual-works and removes it from visual-works.
func (s *VisualWorkStore) DeleteWork(ctx context.Context, workID, actorAccountID string, isAdmin bool, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)

	var existing visualWorkDoc
	err = ds.Collection(colVisualWorks).FindOne(ctx, datastore.Eq("workId", workID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !isAdmin && existing.AuthorAccountID != actorAccountID {
		return api.ErrForbidden
	}

	archived := existing
	archived.Status = api.StatusArchived
	archived.UpdatedAt = ts
	archived.DeletedAt = &ts

	return ds.WithinTx(ctx, func(tx context.Context) error {
		if _, err := ds.Collection(colRemovedVisualWorks).ReplaceOne(tx, datastore.Eq("workId", workID), archived, true); err != nil {
			return err
		}
		if _, err := ds.Collection(colVisualWorks).DeleteOne(tx, datastore.Eq("workId", workID)); err != nil {
			return err
		}
		if existing.SeriesID != "" {
			if err := s.recomputeSeriesChapterCount(tx, ds, existing.SeriesID, ts); err != nil {
				return err
			}
		}
		return nil
	})
}

// ListPublicWorks returns bounded paginated public visual works enforcing kind, sensitivity,
// AIGC, color palette, tag, author, series, youth-mode, and blocking filters.
func (s *VisualWorkStore) ListPublicWorks(ctx context.Context, q api.PublicListQuery) ([]api.VisualWork, int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	if q.YouthOnly && q.Sensitivity == api.SensitivitySensitiveMask {
		return []api.VisualWork{}, 0, nil
	}

	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	ands := []datastore.Filter{
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
	}
	if q.Kind != "" {
		ands = append(ands, datastore.Eq("kind", q.Kind))
	}
	if q.YouthOnly {
		ands = append(ands,
			datastore.Ne("sensitivityRating", api.SensitivitySensitiveMask),
			datastore.Nin("ageRating", []string{"mature", "adult"}),
		)
	}
	if q.Sensitivity != "" {
		ands = append(ands, datastore.Eq("sensitivityRating", q.Sensitivity))
	}
	switch {
	case q.AIGCOnly:
		ands = append(ands, datastore.In("aigcDeclaration", []string{api.AIGCAssisted, api.AIGCGenerated}))
	case q.ExcludeAIGC:
		ands = append(ands, datastore.Eq("aigcDeclaration", api.AIGCNone))
	case q.ExcludeGeneratedAIGC:
		ands = append(ands, datastore.Ne("aigcDeclaration", api.AIGCGenerated))
	}
	if q.ColorHex != "" {
		ands = append(ands, datastore.Eq("dominantColors", q.ColorHex))
	}
	if len(q.TagIDs) > 0 {
		ands = append(ands, datastore.In("tagIds", q.TagIDs))
	}
	if len(q.ExcludedTagIDs) > 0 {
		ands = append(ands, datastore.Nin("tagIds", q.ExcludedTagIDs))
	}
	if q.AuthorUID != nil {
		ands = append(ands, datastore.Eq("authorUid", *q.AuthorUID))
	}
	if len(q.ExcludedAuthors) > 0 {
		ands = append(ands, datastore.Nin("authorAccountId", q.ExcludedAuthors))
	}
	if q.SeriesID != "" {
		ands = append(ands, datastore.Eq("seriesId", q.SeriesID))
	}

	filter := datastore.And(ands...)
	col := ds.Collection(colVisualWorks)
	skip := int64(page-1) * int64(pageSize)
	sortFields := []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("workId")}
	if q.Sort == api.SortPopular {
		sortFields = []datastore.SortField{
			datastore.Desc("likeCount"),
			datastore.Desc("viewCount"),
			datastore.Desc("createdAt"),
			datastore.Desc("workId"),
		}
	}

	deprioritize := q.DeprioritizeGenerated && !q.AIGCOnly && !q.ExcludeAIGC && !q.ExcludeGeneratedAIGC
	if deprioritize {
		var groupRows []struct {
			AIGC  string `store:"aigcDeclaration"`
			Count int64  `store:"count"`
		}
		if err := col.AggregateGroup(ctx, datastore.GroupQuery{
			Match:   filter,
			GroupBy: []string{"aigcDeclaration"},
			Metrics: []datastore.GroupMetric{{As: "count", Func: datastore.AggCount}},
		}, &groupRows); err != nil {
			return nil, 0, err
		}
		var total, nonGenTotal int64
		for _, r := range groupRows {
			total += r.Count
			if r.AIGC != api.AIGCGenerated {
				nonGenTotal += r.Count
			}
		}
		if total == 0 {
			return []api.VisualWork{}, 0, nil
		}

		items := make([]api.VisualWork, 0, pageSize)
		if skip < nonGenTotal {
			take0 := min(int64(pageSize), nonGenTotal-skip)
			var part0 []visualWorkDoc
			if err := col.Find(
				ctx,
				datastore.And(filter, datastore.Ne("aigcDeclaration", api.AIGCGenerated)),
				datastore.FindOptions{Sort: sortFields, Skip: skip, Limit: take0},
				&part0,
			); err != nil {
				return nil, 0, err
			}
			for _, doc := range part0 {
				items = append(items, toAPIWork(doc))
			}
		}
		rem := int64(pageSize) - int64(len(items))
		if rem > 0 {
			skip1 := max(int64(0), skip-nonGenTotal)
			var part1 []visualWorkDoc
			if err := col.Find(
				ctx,
				datastore.And(filter, datastore.Eq("aigcDeclaration", api.AIGCGenerated)),
				datastore.FindOptions{Sort: sortFields, Skip: skip1, Limit: rem},
				&part1,
			); err != nil {
				return nil, 0, err
			}
			for _, doc := range part1 {
				items = append(items, toAPIWork(doc))
			}
		}
		return items, total, nil
	}

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.VisualWork{}, 0, nil
	}
	var docs []visualWorkDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortFields,
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	items := make([]api.VisualWork, 0, len(docs))
	for _, doc := range docs {
		items = append(items, toAPIWork(doc))
	}
	return items, total, nil
}

// ListAuthorWorks returns paginated visual works owned by one author across statuses.
func (s *VisualWorkStore) ListAuthorWorks(ctx context.Context, q api.AuthorListQuery) ([]api.VisualWork, int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	parts := []datastore.Filter{datastore.Eq("authorAccountId", q.AuthorAccountID)}
	if q.Kind != "" {
		parts = append(parts, datastore.Eq("kind", q.Kind))
	}
	if q.Status != "" {
		parts = append(parts, datastore.Eq("status", q.Status))
	}
	if q.SeriesID != "" {
		parts = append(parts, datastore.Eq("seriesId", q.SeriesID))
	}
	filter := datastore.And(parts...)

	col := ds.Collection(colVisualWorks)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.VisualWork{}, 0, nil
	}
	var docs []visualWorkDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("workId")},
		Skip:  int64(page-1) * int64(pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	items := make([]api.VisualWork, 0, len(docs))
	for _, doc := range docs {
		items = append(items, toAPIWork(doc))
	}
	return items, total, nil
}

// ListAdminWorks lists visual works for moderation queues across all statuses (including archived).
func (s *VisualWorkStore) ListAdminWorks(ctx context.Context, q api.AdminListQuery) ([]api.VisualWork, int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	status := strings.ToLower(strings.TrimSpace(q.Status))
	colName := colVisualWorks
	var parts []datastore.Filter
	if status == api.StatusArchived {
		colName = colRemovedVisualWorks
	} else if status != "" && status != "all" {
		parts = append(parts, datastore.Eq("status", status))
	}
	if q.Kind != "" {
		parts = append(parts, datastore.Eq("kind", q.Kind))
	}
	if q.Sensitivity != "" {
		parts = append(parts, datastore.Eq("sensitivityRating", q.Sensitivity))
	}
	if q.AuthorUID != nil && *q.AuthorUID > 0 {
		parts = append(parts, datastore.Eq("authorUid", *q.AuthorUID))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		parts = append(parts, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("description", kw, true),
			datastore.Contains("topics", kw, true),
		))
	}
	var filter datastore.Filter
	if len(parts) > 0 {
		filter = datastore.And(parts...)
	}

	col := ds.Collection(colName)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.VisualWork{}, 0, nil
	}
	var docs []visualWorkDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("workId")},
		Skip:  int64(page-1) * int64(pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	items := make([]api.VisualWork, 0, len(docs))
	for _, doc := range docs {
		if status == api.StatusArchived && doc.Status == "" {
			doc.Status = api.StatusArchived
		}
		items = append(items, toAPIWork(doc))
	}
	return items, total, nil
}

// ApproveWork transitions a pending or rejected visual work to published.
func (s *VisualWorkStore) ApproveWork(ctx context.Context, in api.ApproveInput) (api.VisualWork, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.VisualWork{}, err
	}
	now := s.nowMillis(in.Now)
	var out api.VisualWork
	err = ds.WithinTx(ctx, func(tx context.Context) error {
		var doc visualWorkDoc
		err := ds.Collection(colVisualWorks).FindOne(tx, datastore.Eq("workId", in.WorkID), datastore.FindOneOptions{}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		if doc.Status == api.StatusPublished || doc.Status == api.StatusArchived {
			return api.ErrInvalidState
		}
		doc.Status = api.StatusPublished
		doc.RejectReason = ""
		if in.AgeRating != nil && *in.AgeRating != "" {
			doc.AgeRating = *in.AgeRating
		}
		if in.YouthPoolApproved != nil {
			doc.YouthPoolApproved = *in.YouthPoolApproved
		}
		doc.UpdatedAt = now
		if _, err := ds.Collection(colVisualWorks).ReplaceOne(tx, datastore.Eq("workId", doc.WorkID), doc, false); err != nil {
			return err
		}
		if doc.SeriesID != "" {
			if err := s.recomputeSeriesChapterCount(tx, ds, doc.SeriesID, now); err != nil {
				return err
			}
		}
		out = toAPIWork(doc)
		return nil
	})
	return out, err
}

// RejectWork transitions a pending or published visual work to rejected with a reason.
func (s *VisualWorkStore) RejectWork(ctx context.Context, in api.RejectInput) (api.VisualWork, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.VisualWork{}, err
	}
	now := s.nowMillis(in.Now)
	var out api.VisualWork
	err = ds.WithinTx(ctx, func(tx context.Context) error {
		var doc visualWorkDoc
		err := ds.Collection(colVisualWorks).FindOne(tx, datastore.Eq("workId", in.WorkID), datastore.FindOneOptions{}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		if doc.Status == api.StatusRejected || doc.Status == api.StatusArchived {
			return api.ErrInvalidState
		}
		doc.Status = api.StatusRejected
		doc.RejectReason = in.Reason
		doc.UpdatedAt = now
		if _, err := ds.Collection(colVisualWorks).ReplaceOne(tx, datastore.Eq("workId", doc.WorkID), doc, false); err != nil {
			return err
		}
		if doc.SeriesID != "" {
			if err := s.recomputeSeriesChapterCount(tx, ds, doc.SeriesID, now); err != nil {
				return err
			}
		}
		out = toAPIWork(doc)
		return nil
	})
	return out, err
}

// ModerationRemoveWork marks a visual work rejected for passive moderation.targets@1 takedowns.
func (s *VisualWorkStore) ModerationRemoveWork(ctx context.Context, workID, reason string, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return ds.WithinTx(ctx, func(tx context.Context) error {
		var doc visualWorkDoc
		err := ds.Collection(colVisualWorks).FindOne(tx, datastore.Eq("workId", workID), datastore.FindOneOptions{}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		doc.Status = api.StatusRejected
		doc.RejectReason = reason
		doc.UpdatedAt = ts
		if _, err := ds.Collection(colVisualWorks).ReplaceOne(tx, datastore.Eq("workId", workID), doc, false); err != nil {
			return err
		}
		if doc.SeriesID != "" {
			return s.recomputeSeriesChapterCount(tx, ds, doc.SeriesID, ts)
		}
		return nil
	})
}

// ModerationRestoreWork restores a removed visual work back to published status.
func (s *VisualWorkStore) ModerationRestoreWork(ctx context.Context, workID string, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return ds.WithinTx(ctx, func(tx context.Context) error {
		var doc visualWorkDoc
		err := ds.Collection(colVisualWorks).FindOne(tx, datastore.Eq("workId", workID), datastore.FindOneOptions{}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		doc.Status = api.StatusPublished
		doc.RejectReason = ""
		doc.UpdatedAt = ts
		if _, err := ds.Collection(colVisualWorks).ReplaceOne(tx, datastore.Eq("workId", workID), doc, false); err != nil {
			return err
		}
		if doc.SeriesID != "" {
			return s.recomputeSeriesChapterCount(tx, ds, doc.SeriesID, ts)
		}
		return nil
	})
}

// CreateSeries creates a new manga series.
func (s *VisualWorkStore) CreateSeries(ctx context.Context, in api.CreateSeriesInput) (api.MangaSeries, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.MangaSeries{}, err
	}
	now := s.nowMillis(in.Now)
	seriesID, err := s.newID(now)
	if err != nil {
		return api.MangaSeries{}, err
	}
	readingDir := in.ReadingDirection
	if readingDir == "" {
		readingDir = api.ReadingDirectionRTL
	}
	status := in.Status
	if status == "" {
		status = api.SeriesStatusOngoing
	}
	sensitivity := in.SensitivityRating
	if sensitivity == "" {
		sensitivity = api.SensitivityAllAges
	}
	aigc := in.AIGCDeclaration
	if aigc == "" {
		aigc = api.AIGCNone
	}
	doc := mangaSeriesDoc{
		SeriesID:          seriesID,
		AuthorAccountID:   in.AuthorAccountID,
		AuthorUID:         in.AuthorUID,
		Title:             in.Title,
		Summary:           in.Summary,
		CoverKey:          strings.TrimSpace(in.CoverKey),
		ReadingDirection:  readingDir,
		Status:            status,
		SensitivityRating: sensitivity,
		AIGCDeclaration:   aigc,
		TagIDs:            slices.Clone(in.TagIDs),
		ChapterCount:      0,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	if s.References != nil && doc.CoverKey != "" {
		if err := s.References.Attach(ctx, doc.AuthorAccountID, api.PurposeMangaPage, "manga_series/"+seriesID, "cover", doc.CoverKey); err != nil {
			return api.MangaSeries{}, mapAssetRefError(err)
		}
	}
	if err := ds.Collection(colMangaSeries).InsertOne(ctx, doc); err != nil {
		if s.References != nil && doc.CoverKey != "" {
			_ = s.References.Detach(ctx, doc.AuthorAccountID, api.PurposeMangaPage, "manga_series/"+seriesID, "cover") // Best-effort compensating detach.
		}
		return api.MangaSeries{}, err
	}
	return toAPISeries(doc), nil
}

// GetSeries fetches a manga series by seriesID.
func (s *VisualWorkStore) GetSeries(ctx context.Context, seriesID string) (api.MangaSeries, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.MangaSeries{}, err
	}
	var doc mangaSeriesDoc
	err = ds.Collection(colMangaSeries).FindOne(ctx, datastore.Eq("seriesId", seriesID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.MangaSeries{}, api.ErrSeriesNotFound
	}
	if err != nil {
		return api.MangaSeries{}, err
	}
	return toAPISeries(doc), nil
}

// ListSeries returns paginated manga series matching filters.
func (s *VisualWorkStore) ListSeries(ctx context.Context, q api.ListSeriesQuery) ([]api.MangaSeries, int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	if q.YouthOnly && q.Sensitivity == api.SensitivitySensitiveMask {
		return []api.MangaSeries{}, 0, nil
	}
	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	var ands []datastore.Filter
	if q.AuthorUID != nil {
		ands = append(ands, datastore.Eq("authorUid", *q.AuthorUID))
	}
	if q.Status != "" {
		ands = append(ands, datastore.Eq("status", q.Status))
	}
	if q.YouthOnly {
		ands = append(ands, datastore.Ne("sensitivityRating", api.SensitivitySensitiveMask))
	}
	if q.Sensitivity != "" {
		ands = append(ands, datastore.Eq("sensitivityRating", q.Sensitivity))
	}
	if q.AIGCOnly {
		ands = append(ands, datastore.In("aigcDeclaration", []string{api.AIGCAssisted, api.AIGCGenerated}))
	} else if q.ExcludeAIGC {
		ands = append(ands, datastore.Eq("aigcDeclaration", api.AIGCNone))
	}
	if len(q.TagIDs) > 0 {
		ands = append(ands, datastore.In("tagIds", q.TagIDs))
	}
	if len(q.ExcludedTagIDs) > 0 {
		ands = append(ands, datastore.Nin("tagIds", q.ExcludedTagIDs))
	}
	if len(q.ExcludedAuthors) > 0 {
		ands = append(ands, datastore.Nin("authorAccountId", q.ExcludedAuthors))
	}
	filter := datastore.And(ands...)

	col := ds.Collection(colMangaSeries)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.MangaSeries{}, 0, nil
	}
	var docs []mangaSeriesDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("seriesId")},
		Skip:  int64(page-1) * int64(pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	items := make([]api.MangaSeries, 0, len(docs))
	for _, doc := range docs {
		items = append(items, toAPISeries(doc))
	}
	return items, total, nil
}

// UpdateSeries updates mutable fields on a manga series owned by ActorAccountID.
func (s *VisualWorkStore) UpdateSeries(ctx context.Context, in api.UpdateSeriesInput) (api.MangaSeries, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.MangaSeries{}, err
	}
	now := s.nowMillis(in.Now)

	var existing mangaSeriesDoc
	err = ds.Collection(colMangaSeries).FindOne(ctx, datastore.Eq("seriesId", in.SeriesID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.MangaSeries{}, api.ErrSeriesNotFound
	}
	if err != nil {
		return api.MangaSeries{}, err
	}
	if existing.AuthorAccountID != in.ActorAccountID {
		return api.MangaSeries{}, api.ErrForbidden
	}

	updated := existing
	if in.Title != nil {
		updated.Title = *in.Title
	}
	if in.Summary != nil {
		updated.Summary = *in.Summary
	}
	if in.CoverKey != nil {
		updated.CoverKey = strings.TrimSpace(*in.CoverKey)
	}
	if in.ReadingDirection != nil {
		updated.ReadingDirection = *in.ReadingDirection
	}
	if in.Status != nil {
		updated.Status = *in.Status
	}
	if in.SensitivityRating != nil {
		updated.SensitivityRating = *in.SensitivityRating
	}
	if in.AIGCDeclaration != nil {
		updated.AIGCDeclaration = *in.AIGCDeclaration
	}
	if in.TagIDs != nil {
		updated.TagIDs = slices.Clone(*in.TagIDs)
	}
	updated.UpdatedAt = now

	if s.References != nil && updated.CoverKey != existing.CoverKey {
		entity := "manga_series/" + updated.SeriesID
		if updated.CoverKey != "" {
			if err := s.References.Attach(ctx, updated.AuthorAccountID, api.PurposeMangaPage, entity, "cover", updated.CoverKey); err != nil {
				return api.MangaSeries{}, mapAssetRefError(err)
			}
		} else if existing.CoverKey != "" {
			_ = s.References.Detach(ctx, updated.AuthorAccountID, api.PurposeMangaPage, entity, "cover") // Best-effort detach on cover removal.
		}
	}

	if _, err := ds.Collection(colMangaSeries).ReplaceOne(ctx, datastore.Eq("seriesId", updated.SeriesID), updated, false); err != nil {
		return api.MangaSeries{}, err
	}
	return toAPISeries(updated), nil
}

// DeleteSeries deletes a manga series owned by actorAccountID and detaches its seriesId from chapters.
func (s *VisualWorkStore) DeleteSeries(ctx context.Context, seriesID, actorAccountID string, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)

	var existing mangaSeriesDoc
	err = ds.Collection(colMangaSeries).FindOne(ctx, datastore.Eq("seriesId", seriesID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ErrSeriesNotFound
	}
	if err != nil {
		return err
	}
	if existing.AuthorAccountID != actorAccountID {
		return api.ErrForbidden
	}

	err = ds.WithinTx(ctx, func(tx context.Context) error {
		if _, err := ds.Collection(colMangaSeries).DeleteOne(tx, datastore.Eq("seriesId", seriesID)); err != nil {
			return err
		}
		_, err := ds.Collection(colVisualWorks).UpdateMany(
			tx,
			datastore.Eq("seriesId", seriesID),
			datastore.NewMutation().Set("seriesId", "").Set("updatedAt", ts),
		)
		return err
	})
	if err != nil {
		return err
	}
	if s.References != nil && existing.CoverKey != "" {
		_ = s.References.Detach(ctx, existing.AuthorAccountID, api.PurposeMangaPage, "manga_series/"+seriesID, "cover") // Best-effort detach on deleted series cover.
	}
	return nil
}

// ListSeriesChapters returns ordered chapters belonging to a manga series.
func (s *VisualWorkStore) ListSeriesChapters(ctx context.Context, seriesID string, includeUnpublished bool, youthOnly bool) ([]api.ChapterRef, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	parts := []datastore.Filter{
		datastore.Eq("seriesId", seriesID),
		datastore.Eq("kind", api.KindManga),
	}
	if !includeUnpublished {
		parts = append(parts, datastore.Eq("status", api.StatusPublished))
	} else {
		parts = append(parts, datastore.Ne("status", api.StatusArchived))
	}
	if youthOnly {
		parts = append(parts, datastore.Ne("sensitivityRating", api.SensitivitySensitiveMask))
	}
	var docs []visualWorkDoc
	if err := ds.Collection(colVisualWorks).Find(ctx, datastore.And(parts...), datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Asc("volumeNumber"),
			datastore.Asc("chapterNumber"),
			datastore.Asc("createdAt"),
			datastore.Asc("workId"),
		},
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.ChapterRef, 0, len(docs))
	for _, doc := range docs {
		out = append(out, toChapterRef(doc))
	}
	return out, nil
}

// GetChapterNavigation computes series context and previous/next chapter links for workID.
func (s *VisualWorkStore) GetChapterNavigation(ctx context.Context, workID string, youthOnly bool) (api.NavigationResult, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.NavigationResult{}, err
	}
	var doc visualWorkDoc
	err = ds.Collection(colVisualWorks).FindOne(ctx, datastore.Eq("workId", workID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.NavigationResult{}, api.ErrNotFound
	}
	if err != nil {
		return api.NavigationResult{}, err
	}

	curRef := toChapterRef(doc)
	if doc.SeriesID == "" {
		return api.NavigationResult{
			CurrentChapter: curRef,
			TotalChapters:  1,
		}, nil
	}

	var seriesDoc mangaSeriesDoc
	var seriesPtr *api.MangaSeries
	if sErr := ds.Collection(colMangaSeries).FindOne(ctx, datastore.Eq("seriesId", doc.SeriesID), datastore.FindOneOptions{}, &seriesDoc); sErr == nil {
		sVal := toAPISeries(seriesDoc)
		seriesPtr = &sVal
	} else if !errors.Is(sErr, datastore.ErrNotFound) {
		return api.NavigationResult{}, sErr
	}

	chapters, err := s.ListSeriesChapters(ctx, doc.SeriesID, false, youthOnly)
	if err != nil {
		return api.NavigationResult{}, err
	}

	var prev, next *api.ChapterRef
	idx := -1
	for i := range chapters {
		if chapters[i].WorkID == workID {
			idx = i
			break
		}
	}
	if idx >= 0 {
		if idx > 0 {
			p := chapters[idx-1]
			prev = &p
		}
		if idx+1 < len(chapters) {
			n := chapters[idx+1]
			next = &n
		}
	}

	return api.NavigationResult{
		Series:          seriesPtr,
		CurrentChapter:  curRef,
		PreviousChapter: prev,
		NextChapter:     next,
		TotalChapters:   int64(len(chapters)),
	}, nil
}

func spaceFilter(q api.SpaceListQuery) datastore.Filter {
	parts := []datastore.Filter{
		datastore.Eq("authorAccountId", q.AuthorAccountID),
		datastore.Eq("status", api.StatusPublished),
	}
	if !q.IncludeAllVisibles {
		if q.IncludeFollowers {
			parts = append(parts, datastore.In("visibility", []string{api.VisibilityPublic, api.VisibilityFollowersOnly}))
		} else {
			parts = append(parts, datastore.Eq("visibility", api.VisibilityPublic))
		}
	}
	if q.MinCreatedAt > 0 {
		parts = append(parts, datastore.Gte("createdAt", q.MinCreatedAt))
	}
	if q.YouthOnly {
		parts = append(parts,
			datastore.Ne("sensitivityRating", api.SensitivitySensitiveMask),
			datastore.Nin("ageRating", []string{"mature", "adult"}),
		)
	}
	if trimmed := strings.TrimSpace(q.Query); trimmed != "" {
		parts = append(parts, datastore.Or(
			datastore.Contains("title", trimmed, true),
			datastore.Contains("description", trimmed, true),
		))
	}
	return datastore.And(parts...)
}

// ListSpaceWorks queries visual works for space.works@1.
func (s *VisualWorkStore) ListSpaceWorks(ctx context.Context, q api.SpaceListQuery) ([]api.VisualWork, bool, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	filter := spaceFilter(q)
	if q.CursorTime > 0 && q.CursorID != "" {
		cursorCond := datastore.Or(
			datastore.Lt("createdAt", q.CursorTime),
			datastore.And(datastore.Eq("createdAt", q.CursorTime), datastore.Lt("workId", q.CursorID)),
		)
		filter = datastore.And(filter, cursorCond)
	}
	sortFields := []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("workId")}
	if q.Sort == api.SortPopular {
		sortFields = []datastore.SortField{
			datastore.Desc("likeCount"),
			datastore.Desc("viewCount"),
			datastore.Desc("createdAt"),
			datastore.Desc("workId"),
		}
	}
	var docs []visualWorkDoc
	if err := ds.Collection(colVisualWorks).Find(ctx, filter, datastore.FindOptions{
		Sort:  sortFields,
		Limit: int64(limit + 1),
	}, &docs); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	rows := make([]api.VisualWork, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, toAPIWork(doc))
	}
	return rows, hasMore, nil
}

// CountSpaceWorks counts visual works for space.works@1.
func (s *VisualWorkStore) CountSpaceWorks(ctx context.Context, q api.SpaceListQuery) (int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	return ds.Collection(colVisualWorks).Count(ctx, spaceFilter(q))
}

// ListFeedWorks lists published public/followers works authored by followed accounts for feed.sources@1.
func (s *VisualWorkStore) ListFeedWorks(ctx context.Context, q content.FeedQuery) ([]api.VisualWork, bool, error) {
	if len(q.AuthorAccountIDs) == 0 {
		return []api.VisualWork{}, false, nil
	}
	ds, err := s.requireStore()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	ands := []datastore.Filter{
		datastore.In("authorAccountId", q.AuthorAccountIDs),
		datastore.Eq("status", api.StatusPublished),
		datastore.In("visibility", []string{api.VisibilityPublic, api.VisibilityFollowersOnly}),
	}
	if q.HasCursor && q.BeforeCreatedAt > 0 {
		ands = append(ands, datastore.Or(
			datastore.Lt("createdAt", q.BeforeCreatedAt),
			datastore.And(datastore.Eq("createdAt", q.BeforeCreatedAt), datastore.Lt("workId", q.BeforeID)),
		))
	}
	var docs []visualWorkDoc
	if err := ds.Collection(colVisualWorks).Find(ctx, datastore.And(ands...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("workId")},
		Limit: int64(limit + 1),
	}, &docs); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	rows := make([]api.VisualWork, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, toAPIWork(doc))
	}
	return rows, hasMore, nil
}

// SearchLocalWorks executes fallback search for search.sources@1.
func (s *VisualWorkStore) SearchLocalWorks(ctx context.Context, q content.SearchFallbackQuery) ([]api.VisualWork, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	ands := []datastore.Filter{
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		ands = append(ands, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("description", kw, true),
			datastore.Contains("topics", kw, true),
		))
	}
	if q.AuthorUID != nil {
		ands = append(ands, datastore.Eq("authorUid", *q.AuthorUID))
	}
	if q.PublishedFrom != nil {
		ands = append(ands, datastore.Gte("createdAt", *q.PublishedFrom))
	}
	if q.PublishedTo != nil {
		ands = append(ands, datastore.Lte("createdAt", *q.PublishedTo))
	}
	sortFields := []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("workId")}
	if q.SortBy == "views" || q.SortBy == "popular" {
		sortFields = []datastore.SortField{datastore.Desc("likeCount"), datastore.Desc("viewCount"), datastore.Desc("createdAt")}
	}
	var docs []visualWorkDoc
	if err := ds.Collection(colVisualWorks).Find(ctx, datastore.And(ands...), datastore.FindOptions{
		Sort:  sortFields,
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	rows := make([]api.VisualWork, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, toAPIWork(doc))
	}
	return rows, nil
}

// ListWorksByTagIDs lists public visual works tagged with any of q.TagIDs for tags.content-sources@1.
func (s *VisualWorkStore) ListWorksByTagIDs(ctx context.Context, q content.TagContentQuery) ([]api.VisualWork, bool, error) {
	if len(q.TagIDs) == 0 {
		return []api.VisualWork{}, false, nil
	}
	ds, err := s.requireStore()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	ands := []datastore.Filter{
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
		datastore.In("tagIds", q.TagIDs),
	}
	if q.YouthOnly {
		ands = append(ands,
			datastore.Ne("sensitivityRating", api.SensitivitySensitiveMask),
			datastore.Nin("ageRating", []string{"mature", "adult"}),
		)
	}
	if len(q.BlockedAuthors) > 0 {
		ands = append(ands, datastore.Nin("authorAccountId", q.BlockedAuthors))
	}
	if len(q.BlockedTagIDs) > 0 {
		ands = append(ands, datastore.Nin("tagIds", q.BlockedTagIDs))
	}
	if q.HasCursor && q.BeforeTime > 0 {
		ands = append(ands, datastore.Or(
			datastore.Lt("createdAt", q.BeforeTime),
			datastore.And(datastore.Eq("createdAt", q.BeforeTime), datastore.Lt("workId", q.BeforeID)),
		))
	}
	sortFields := []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("workId")}
	if q.Sort == "hot" {
		sortFields = []datastore.SortField{
			datastore.Desc("likeCount"),
			datastore.Desc("viewCount"),
			datastore.Desc("createdAt"),
			datastore.Desc("workId"),
		}
	}
	var docs []visualWorkDoc
	if err := ds.Collection(colVisualWorks).Find(ctx, datastore.And(ands...), datastore.FindOptions{
		Sort:  sortFields,
		Limit: int64(limit + 1),
	}, &docs); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	rows := make([]api.VisualWork, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, toAPIWork(doc))
	}
	return rows, hasMore, nil
}

// CountWorksByTagIDs counts public visual works tagged with any of tagIDs for tags.content-sources@1.
func (s *VisualWorkStore) CountWorksByTagIDs(ctx context.Context, tagIDs []int64) (int64, error) {
	if len(tagIDs) == 0 {
		return 0, nil
	}
	ds, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	return ds.Collection(colVisualWorks).Count(ctx, datastore.And(
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
		datastore.In("tagIds", tagIDs),
	))
}

// ExportAccountData exports all visual works and manga series owned by accountID for dataexport.sources@1.
func (s *VisualWorkStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.ExportBundle{}, err
	}
	bundle := api.ExportBundle{
		Works:  []api.VisualWork{},
		Series: []api.MangaSeries{},
	}
	var workDocs []visualWorkDoc
	if err := ds.Collection(colVisualWorks).Find(
		ctx,
		datastore.Eq("authorAccountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&workDocs,
	); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range workDocs {
		bundle.Works = append(bundle.Works, toAPIWork(doc))
	}

	var seriesDocs []mangaSeriesDoc
	if err := ds.Collection(colMangaSeries).Find(
		ctx,
		datastore.Eq("authorAccountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&seriesDocs,
	); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range seriesDocs {
		bundle.Series = append(bundle.Series, toAPISeries(doc))
	}
	return bundle, nil
}

// CleanupAccountData deletes private/pending/rejected works during account anonymization for accounts.cleanup@1.
func (s *VisualWorkStore) CleanupAccountData(ctx context.Context, accountID string) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	now := s.nowMillis(0)
	return ds.WithinTx(ctx, func(tx context.Context) error {
		if _, err := ds.Collection(colVisualWorks).DeleteMany(tx, datastore.And(
			datastore.Eq("authorAccountId", accountID),
			datastore.Or(
				datastore.Eq("visibility", api.VisibilityPrivate),
				datastore.In("status", []string{api.StatusPending, api.StatusRejected}),
			),
		)); err != nil {
			return err
		}
		_, err := ds.Collection(colVisualWorks).UpdateMany(
			tx,
			datastore.Eq("authorAccountId", accountID),
			datastore.NewMutation().Set("ipRegion", nil).Set("updatedAt", now),
		)
		return err
	})
}
