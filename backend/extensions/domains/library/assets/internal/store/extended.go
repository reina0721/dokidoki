package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	assetMetadataCol     = "media-asset-metadata"
	multipartSessionsCol = "media-multipart-sessions"
)

type variantDoc struct {
	Preset string `bson:"preset"`
	Format string `bson:"format"`
	Width  int    `bson:"width"`
	Height int    `bson:"height"`
	Key    string `bson:"key"`
	Bytes  int64  `bson:"bytes"`
}

type metadataDoc struct {
	AssetKey  string       `bson:"assetKey"`
	Owner     string       `bson:"owner"`
	Purpose   string       `bson:"purpose"`
	Width     int          `bson:"width"`
	Height    int          `bson:"height"`
	BlurHash  string       `bson:"blurhash"`
	Status    string       `bson:"status"`
	Variants  []variantDoc `bson:"variants,omitempty"`
	UpdatedAt int64        `bson:"updatedAt"`
}

type multipartSessionDoc struct {
	UploadID         string    `bson:"uploadId"`
	ProviderUploadID string    `bson:"providerUploadId"`
	ObjectKey        string    `bson:"objectKey"`
	Owner            string    `bson:"owner"`
	Purpose          string    `bson:"purpose"`
	ContentType      string    `bson:"contentType"`
	DeclaredBytes    int64     `bson:"declaredBytes"`
	Status           string    `bson:"status"`
	CreatedAt        time.Time `bson:"createdAt"`
	ExpiresAt        time.Time `bson:"expiresAt"`
}

func (s Store) UpsertMetadata(ctx context.Context, meta api.AssetMetadata) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	if meta.AssetKey == "" {
		return errors.New("assetKey is required")
	}
	variants := make([]variantDoc, 0, len(meta.Variants))
	for _, v := range meta.Variants {
		variants = append(variants, variantDoc{
			Preset: v.Preset,
			Format: v.Format,
			Width:  v.Width,
			Height: v.Height,
			Key:    v.Key,
			Bytes:  v.Bytes,
		})
	}
	set := bson.M{
		"owner":     meta.Owner,
		"purpose":   meta.Purpose,
		"width":     meta.Width,
		"height":    meta.Height,
		"blurhash":  meta.BlurHash,
		"status":    meta.Status,
		"variants":  variants,
		"updatedAt": meta.UpdatedAt,
	}
	_, err = db.Collection(assetMetadataCol).UpdateOne(
		ctx,
		bson.M{"assetKey": meta.AssetKey},
		bson.M{"$set": set, "$setOnInsert": bson.M{"assetKey": meta.AssetKey}},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (s Store) GetMetadata(ctx context.Context, assetKey string) (api.AssetMetadata, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.AssetMetadata{}, false, err
	}
	var doc metadataDoc
	err = db.Collection(assetMetadataCol).FindOne(ctx, bson.M{"assetKey": assetKey}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.AssetMetadata{}, false, nil
	}
	if err != nil {
		return api.AssetMetadata{}, false, err
	}
	return toAPIMetadata(doc), true, nil
}

func (s Store) BatchMetadata(ctx context.Context, assetKeys []string) (map[string]api.AssetMetadata, error) {
	out := make(map[string]api.AssetMetadata, len(assetKeys))
	if len(assetKeys) == 0 {
		return out, nil
	}
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(assetMetadataCol).Find(ctx, bson.M{"assetKey": bson.M{"$in": assetKeys}})
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors do not affect already decoded metadata rows.
		_ = cur.Close(ctx)
	}()
	for cur.Next(ctx) {
		var doc metadataDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		out[doc.AssetKey] = toAPIMetadata(doc)
	}
	return out, cur.Err()
}

func toAPIMetadata(doc metadataDoc) api.AssetMetadata {
	variants := make([]api.ImageVariantRecord, 0, len(doc.Variants))
	for _, v := range doc.Variants {
		variants = append(variants, api.ImageVariantRecord{
			Preset: v.Preset,
			Format: v.Format,
			Width:  v.Width,
			Height: v.Height,
			Key:    v.Key,
			Bytes:  v.Bytes,
		})
	}
	return api.AssetMetadata{
		AssetKey:  doc.AssetKey,
		Owner:     doc.Owner,
		Purpose:   doc.Purpose,
		Width:     doc.Width,
		Height:    doc.Height,
		BlurHash:  doc.BlurHash,
		Status:    doc.Status,
		Variants:  variants,
		UpdatedAt: doc.UpdatedAt,
	}
}

func (s Store) CreateMultipartSession(ctx context.Context, rec api.MultipartSessionRecord) error {
	db, err := s.database()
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
		CreatedAt:        rec.CreatedAt,
		ExpiresAt:        rec.ExpiresAt,
	}
	_, err = db.Collection(multipartSessionsCol).InsertOne(ctx, doc)
	return err
}

func (s Store) FindMultipartSession(ctx context.Context, uploadID string) (api.MultipartSessionRecord, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.MultipartSessionRecord{}, false, err
	}
	var doc multipartSessionDoc
	err = db.Collection(multipartSessionsCol).FindOne(ctx, bson.M{"uploadId": uploadID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return false, err
	}
	res, err := db.Collection(multipartSessionsCol).UpdateOne(
		ctx,
		bson.M{"uploadId": uploadID, "status": expectedStatus},
		bson.M{"$set": bson.M{"status": newStatus}},
	)
	if err != nil {
		return false, err
	}
	return res.MatchedCount == 1, nil
}
