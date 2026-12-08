package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

const (
	assetMetadataCol     = "media-asset-metadata"
	multipartSessionsCol = "media-multipart-sessions"
)

type variantDoc struct {
	Preset string `store:"preset"`
	Format string `store:"format"`
	Width  int    `store:"width"`
	Height int    `store:"height"`
	Key    string `store:"key"`
	Bytes  int64  `store:"bytes"`
}

type exifDoc struct {
	Make         string `store:"make,omitempty"`
	Model        string `store:"model,omitempty"`
	LensModel    string `store:"lensModel,omitempty"`
	FocalLength  string `store:"focalLength,omitempty"`
	Aperture     string `store:"aperture,omitempty"`
	ExposureTime string `store:"exposureTime,omitempty"`
	ISO          int    `store:"iso,omitempty"`
	TakenAt      int64  `store:"takenAt,omitempty"`
	Orientation  int    `store:"orientation,omitempty"`
	ColorSpace   string `store:"colorSpace,omitempty"`
	HasGPS       bool   `store:"hasGps,omitempty"`
	GPSScrubbed  bool   `store:"gpsScrubbed,omitempty"`
}

type metadataDoc struct {
	AssetKey       string       `store:"assetKey"`
	Owner          string       `store:"owner"`
	Purpose        string       `store:"purpose"`
	Width          int          `store:"width"`
	Height         int          `store:"height"`
	BlurHash       string       `store:"blurhash"`
	Status         string       `store:"status"`
	Variants       []variantDoc `store:"variants,omitempty"`
	EXIF           *exifDoc     `store:"exif,omitempty"`
	DominantColors []string     `store:"dominantColors,omitempty"`
	EXIFScrubbed   bool         `store:"exifScrubbed,omitempty"`
	ScrubbedKey    string       `store:"scrubbedKey,omitempty"`
	UpdatedAt      int64        `store:"updatedAt"`
}

type multipartSessionDoc struct {
	UploadID         string    `store:"uploadId"`
	ProviderUploadID string    `store:"providerUploadId"`
	ObjectKey        string    `store:"objectKey"`
	Owner            string    `store:"owner"`
	Purpose          string    `store:"purpose"`
	ContentType      string    `store:"contentType"`
	DeclaredBytes    int64     `store:"declaredBytes"`
	Status           string    `store:"status"`
	CreatedAt        time.Time `store:"createdAt"`
	ExpiresAt        time.Time `store:"expiresAt"`
}

func (s Store) UpsertMetadata(ctx context.Context, meta api.AssetMetadata) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	if meta.AssetKey == "" {
		return errors.New("assetKey is required")
	}
	mut := datastore.NewMutation().
		Set("owner", meta.Owner).
		Set("purpose", meta.Purpose).
		Set("width", meta.Width).
		Set("height", meta.Height).
		Set("blurhash", meta.BlurHash).
		Set("status", meta.Status).
		Set("variants", toVariantDocs(meta.Variants)).
		Set("updatedAt", meta.UpdatedAt).
		SetOnInsert("assetKey", meta.AssetKey)
	_, err = ds.Collection(assetMetadataCol).UpdateOne(
		ctx,
		datastore.Eq("assetKey", meta.AssetKey),
		mut,
		true,
	)
	return err
}

func (s Store) UpsertExtendedMetadata(ctx context.Context, meta api.AssetExtendedMetadata) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	if meta.AssetKey == "" {
		return errors.New("assetKey is required")
	}
	_, err = ds.Collection(assetMetadataCol).UpdateOne(
		ctx,
		datastore.Eq("assetKey", meta.AssetKey),
		buildExtendedMetadataUpdate(meta),
		true,
	)
	return err
}

func buildExtendedMetadataUpdate(meta api.AssetExtendedMetadata) datastore.Mutation {
	mut := datastore.NewMutation().
		Set("owner", meta.Owner).
		Set("purpose", meta.Purpose).
		Set("width", meta.Width).
		Set("height", meta.Height).
		Set("blurhash", meta.BlurHash).
		Set("status", meta.Status).
		Set("variants", toVariantDocs(meta.Variants)).
		Set("updatedAt", meta.UpdatedAt).
		SetOnInsert("assetKey", meta.AssetKey)

	if meta.EXIF != nil {
		mut = mut.Set("exif", toEXIFDoc(*meta.EXIF))
	} else {
		mut = mut.Unset("exif")
	}
	if len(meta.DominantColors) > 0 {
		mut = mut.Set("dominantColors", slices.Clone(meta.DominantColors))
	} else {
		mut = mut.Unset("dominantColors")
	}
	if meta.EXIFScrubbed {
		mut = mut.Set("exifScrubbed", true)
	} else {
		mut = mut.Unset("exifScrubbed")
	}
	if meta.ScrubbedKey != "" {
		mut = mut.Set("scrubbedKey", meta.ScrubbedKey)
	} else {
		mut = mut.Unset("scrubbedKey")
	}
	return mut
}

func (s Store) GetMetadata(ctx context.Context, assetKey string) (api.AssetMetadata, bool, error) {
	doc, found, err := s.findMetadataDoc(ctx, assetKey)
	if err != nil || !found {
		return api.AssetMetadata{}, found, err
	}
	return toAPIMetadata(doc), true, nil
}

func (s Store) GetExtendedMetadata(ctx context.Context, assetKey string) (api.AssetExtendedMetadata, bool, error) {
	doc, found, err := s.findMetadataDoc(ctx, assetKey)
	if err != nil || !found {
		return api.AssetExtendedMetadata{}, found, err
	}
	return toAPIExtendedMetadata(doc), true, nil
}

func (s Store) findMetadataDoc(ctx context.Context, assetKey string) (metadataDoc, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return metadataDoc{}, false, err
	}
	var doc metadataDoc
	err = ds.Collection(assetMetadataCol).FindOne(ctx, datastore.Eq("assetKey", assetKey), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return metadataDoc{}, false, nil
	}
	if err != nil {
		return metadataDoc{}, false, err
	}
	return doc, true, nil
}

func (s Store) BatchMetadata(ctx context.Context, assetKeys []string) (map[string]api.AssetMetadata, error) {
	docs, err := s.findMetadataDocs(ctx, assetKeys)
	if err != nil {
		return nil, err
	}
	out := make(map[string]api.AssetMetadata, len(docs))
	for _, doc := range docs {
		out[doc.AssetKey] = toAPIMetadata(doc)
	}
	return out, nil
}

func (s Store) BatchExtendedMetadata(ctx context.Context, assetKeys []string) (map[string]api.AssetExtendedMetadata, error) {
	docs, err := s.findMetadataDocs(ctx, assetKeys)
	if err != nil {
		return nil, err
	}
	out := make(map[string]api.AssetExtendedMetadata, len(docs))
	for _, doc := range docs {
		out[doc.AssetKey] = toAPIExtendedMetadata(doc)
	}
	return out, nil
}

func (s Store) findMetadataDocs(ctx context.Context, assetKeys []string) ([]metadataDoc, error) {
	if len(assetKeys) == 0 {
		return nil, nil
	}
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	var docs []metadataDoc
	if err := ds.Collection(assetMetadataCol).Find(ctx, datastore.In("assetKey", assetKeys), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	return docs, nil
}

func toVariantDocs(items []api.ImageVariantRecord) []variantDoc {
	variants := make([]variantDoc, 0, len(items))
	for _, v := range items {
		variants = append(variants, variantDoc{
			Preset: v.Preset,
			Format: v.Format,
			Width:  v.Width,
			Height: v.Height,
			Key:    v.Key,
			Bytes:  v.Bytes,
		})
	}
	return variants
}

func toAPIVariants(items []variantDoc) []api.ImageVariantRecord {
	variants := make([]api.ImageVariantRecord, 0, len(items))
	for _, v := range items {
		variants = append(variants, api.ImageVariantRecord{
			Preset: v.Preset,
			Format: v.Format,
			Width:  v.Width,
			Height: v.Height,
			Key:    v.Key,
			Bytes:  v.Bytes,
		})
	}
	return variants
}

func toEXIFDoc(exif api.AssetEXIF) exifDoc {
	return exifDoc{
		Make:         exif.Make,
		Model:        exif.Model,
		LensModel:    exif.LensModel,
		FocalLength:  exif.FocalLength,
		Aperture:     exif.Aperture,
		ExposureTime: exif.ExposureTime,
		ISO:          exif.ISO,
		TakenAt:      exif.TakenAt,
		Orientation:  exif.Orientation,
		ColorSpace:   exif.ColorSpace,
		HasGPS:       exif.HasGPS,
		GPSScrubbed:  exif.GPSScrubbed,
	}
}

func toAPIEXIF(doc *exifDoc) *api.AssetEXIF {
	if doc == nil {
		return nil
	}
	return &api.AssetEXIF{
		Make:         doc.Make,
		Model:        doc.Model,
		LensModel:    doc.LensModel,
		FocalLength:  doc.FocalLength,
		Aperture:     doc.Aperture,
		ExposureTime: doc.ExposureTime,
		ISO:          doc.ISO,
		TakenAt:      doc.TakenAt,
		Orientation:  doc.Orientation,
		ColorSpace:   doc.ColorSpace,
		HasGPS:       doc.HasGPS,
		GPSScrubbed:  doc.GPSScrubbed,
	}
}

func toAPIMetadata(doc metadataDoc) api.AssetMetadata {
	return api.AssetMetadata{
		AssetKey:  doc.AssetKey,
		Owner:     doc.Owner,
		Purpose:   doc.Purpose,
		Width:     doc.Width,
		Height:    doc.Height,
		BlurHash:  doc.BlurHash,
		Status:    doc.Status,
		Variants:  toAPIVariants(doc.Variants),
		UpdatedAt: doc.UpdatedAt,
	}
}

func toAPIExtendedMetadata(doc metadataDoc) api.AssetExtendedMetadata {
	return api.AssetExtendedMetadata{
		AssetKey:       doc.AssetKey,
		Owner:          doc.Owner,
		Purpose:        doc.Purpose,
		Width:          doc.Width,
		Height:         doc.Height,
		BlurHash:       doc.BlurHash,
		Status:         doc.Status,
		Variants:       toAPIVariants(doc.Variants),
		UpdatedAt:      doc.UpdatedAt,
		EXIF:           toAPIEXIF(doc.EXIF),
		DominantColors: slices.Clone(doc.DominantColors),
		EXIFScrubbed:   doc.EXIFScrubbed,
		ScrubbedKey:    doc.ScrubbedKey,
	}
}

func (s Store) CreateMultipartSession(ctx context.Context, rec api.MultipartSessionRecord) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	doc := multipartSessionDoc{
		UploadID:         rec.UploadID,
		ProviderUploadID: rec.ProviderUploadID,
		ObjectKey:        rec.ObjectKey,
		Owner:            rec.Owner,
		Purpose:          rec.Purpose,
		ContentType:      rec.ContentType,
		DeclaredBytes:    rec.DeclaredBytes,
		Status:           rec.Status,
		CreatedAt:        rec.CreatedAt.UTC(),
		ExpiresAt:        rec.ExpiresAt.UTC(),
	}
	return ds.Collection(multipartSessionsCol).InsertOne(ctx, doc)
}

func (s Store) FindMultipartSession(ctx context.Context, uploadID string) (api.MultipartSessionRecord, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return api.MultipartSessionRecord{}, false, err
	}
	var doc multipartSessionDoc
	err = ds.Collection(multipartSessionsCol).FindOne(ctx, datastore.Eq("uploadId", uploadID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.MultipartSessionRecord{}, false, nil
	}
	if err != nil {
		return api.MultipartSessionRecord{}, false, err
	}
	return api.MultipartSessionRecord{
		UploadID:         doc.UploadID,
		ProviderUploadID: doc.ProviderUploadID,
		ObjectKey:        doc.ObjectKey,
		Owner:            doc.Owner,
		Purpose:          doc.Purpose,
		ContentType:      doc.ContentType,
		DeclaredBytes:    doc.DeclaredBytes,
		Status:           doc.Status,
		CreatedAt:        doc.CreatedAt,
		ExpiresAt:        doc.ExpiresAt,
	}, true, nil
}

func (s Store) MarkMultipartStatus(ctx context.Context, uploadID, expectedStatus, newStatus string) (bool, error) {
	ds, err := s.ds()
	if err != nil {
		return false, err
	}
	res, err := ds.Collection(multipartSessionsCol).UpdateOne(
		ctx,
		datastore.And(datastore.Eq("uploadId", uploadID), datastore.Eq("status", expectedStatus)),
		datastore.NewMutation().Set("status", newStatus),
		false,
	)
	if err != nil {
		return false, err
	}
	return res.Matched == 1, nil
}
