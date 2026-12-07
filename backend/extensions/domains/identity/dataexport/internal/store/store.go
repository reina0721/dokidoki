package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type exportDoc struct {
	ExportID            string `bson:"exportId"`
	AccountID           string `bson:"accountId"`
	Status              string `bson:"status"`
	ObjectKey           string `bson:"objectKey,omitempty"`
	FileSizeBytes       int64  `bson:"fileSizeBytes,omitempty"`
	ArchivePasswordHint string `bson:"archivePasswordHint,omitempty"`
	RequestedAt         int64  `bson:"requestedAt"`
	ReadyAt             *int64 `bson:"readyAt,omitempty"`
	ExpiresAt           *int64 `bson:"expiresAt,omitempty"`
	ErrorCode           string `bson:"errorCode,omitempty"`
}

func (d exportDoc) toAPI() api.ExportRecord {
	var readyAt, expiresAt *int64
	if d.ReadyAt != nil {
		v := *d.ReadyAt
		readyAt = &v
	}
	if d.ExpiresAt != nil {
		v := *d.ExpiresAt
		expiresAt = &v
	}
	return api.ExportRecord{
		ExportID:            d.ExportID,
		AccountID:           d.AccountID,
		Status:              d.Status,
		ObjectKey:           d.ObjectKey,
		FileSizeBytes:       d.FileSizeBytes,
		ArchivePasswordHint: d.ArchivePasswordHint,
		RequestedAt:         d.RequestedAt,
		ReadyAt:             readyAt,
		ExpiresAt:           expiresAt,
		ErrorCode:           d.ErrorCode,
	}
}

// Store implements api.Store over the user-data-exports MongoDB collection.
type Store struct {
	database docconn.Connection
	clock    clock.Source
}

func New(conn docconn.Connection, clk clock.Source) *Store {
	return &Store{database: conn, clock: clk}
}

func (s *Store) db() (*mongo.Database, error) {
	db := docconn.Database(s.database)
	if db == nil {
		return nil, api.ErrStoreUnavailable
	}
	return db, nil
}

func (s *Store) FindBlockingExport(ctx context.Context, accountID string, sinceMillis int64) (api.ExportRecord, bool, error) {
	db, err := s.db()
	if err != nil {
		return api.ExportRecord{}, false, err
	}
	filter := bson.M{
		"accountId": accountID,
		"$or": bson.A{
			bson.M{"status": bson.M{"$in": bson.A{api.StatusQueued, api.StatusProcessing}}},
			bson.M{
				"status":      bson.M{"$ne": api.StatusFailed},
				"requestedAt": bson.M{"$gt": sinceMillis},
			},
		},
	}
	var doc exportDoc
	err = db.Collection(collectionName).FindOne(
		ctx,
		filter,
		options.FindOne().SetSort(bson.D{{Key: "requestedAt", Value: -1}}),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ExportRecord{}, false, nil
	}
	if err != nil {
		return api.ExportRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *Store) Create(ctx context.Context, rec api.ExportRecord) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	doc := exportDoc{
		ExportID:            rec.ExportID,
		AccountID:           rec.AccountID,
		Status:              rec.Status,
		ObjectKey:           rec.ObjectKey,
		FileSizeBytes:       rec.FileSizeBytes,
		ArchivePasswordHint: rec.ArchivePasswordHint,
		RequestedAt:         rec.RequestedAt,
		ReadyAt:             rec.ReadyAt,
		ExpiresAt:           rec.ExpiresAt,
		ErrorCode:           rec.ErrorCode,
	}
	_, err = db.Collection(collectionName).InsertOne(ctx, doc)
	return err
}

func (s *Store) FindByID(ctx context.Context, exportID string) (api.ExportRecord, bool, error) {
	db, err := s.db()
	if err != nil {
		return api.ExportRecord{}, false, err
	}
	var doc exportDoc
	err = db.Collection(collectionName).FindOne(ctx, bson.M{"exportId": exportID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ExportRecord{}, false, nil
	}
	if err != nil {
		return api.ExportRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *Store) ListByAccount(ctx context.Context, accountID string, skip, limit int64) (api.ListResult, error) {
	db, err := s.db()
	if err != nil {
		return api.ListResult{}, err
	}
	col := db.Collection(collectionName)
	filter := bson.M{"accountId": accountID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return api.ListResult{}, err
	}
	if total == 0 {
		return api.ListResult{Items: []api.ExportRecord{}, Total: 0}, nil
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "requestedAt", Value: -1}, {Key: "exportId", Value: -1}}).
		SetSkip(skip).
		SetLimit(limit)
	cursor, err := col.Find(ctx, filter, opts)
	if err != nil {
		return api.ListResult{}, err
	}
	defer func() {
		_ = cursor.Close(ctx) // Closing exhausted MongoDB cursor after decoding all export rows.
	}()
	var docs []exportDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return api.ListResult{}, err
	}
	items := make([]api.ExportRecord, 0, len(docs))
	for _, d := range docs {
		items = append(items, d.toAPI())
	}
	return api.ListResult{Items: items, Total: total}, nil
}

func (s *Store) MarkProcessing(ctx context.Context, exportID string) (bool, error) {
	db, err := s.db()
	if err != nil {
		return false, err
	}
	res, err := db.Collection(collectionName).UpdateOne(
		ctx,
		bson.M{
			"exportId": exportID,
			"status":   bson.M{"$in": bson.A{api.StatusQueued, api.StatusProcessing}},
		},
		bson.M{
			"$set":   bson.M{"status": api.StatusProcessing},
			"$unset": bson.M{"errorCode": ""},
		},
	)
	if err != nil {
		return false, err
	}
	return res.MatchedCount > 0, nil
}

func (s *Store) MarkReady(ctx context.Context, exportID, objectKey string, fileSizeBytes, readyAt, expiresAt int64) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	_, err = db.Collection(collectionName).UpdateOne(
		ctx,
		bson.M{"exportId": exportID},
		bson.M{
			"$set": bson.M{
				"status":        api.StatusReady,
				"objectKey":     objectKey,
				"fileSizeBytes": fileSizeBytes,
				"readyAt":       readyAt,
				"expiresAt":     expiresAt,
			},
			"$unset": bson.M{"errorCode": ""},
		},
	)
	return err
}

func (s *Store) MarkFailed(ctx context.Context, exportID, errorCode string) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	_, err = db.Collection(collectionName).UpdateOne(
		ctx,
		bson.M{
			"exportId": exportID,
			"status":   bson.M{"$in": bson.A{api.StatusQueued, api.StatusProcessing}},
		},
		bson.M{
			"$set": bson.M{
				"status":    api.StatusFailed,
				"errorCode": errorCode,
			},
		},
	)
	return err
}

func (s *Store) ListExpiredReady(ctx context.Context, nowMillis int64, limit int64) ([]api.ExportRecord, error) {
	db, err := s.db()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	filter := bson.M{
		"status":    api.StatusReady,
		"expiresAt": bson.M{"$lte": nowMillis},
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "expiresAt", Value: 1}}).
		SetLimit(limit)
	cursor, err := db.Collection(collectionName).Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cursor.Close(ctx) // Closing exhausted MongoDB cursor after reading expired export rows.
	}()
	var docs []exportDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	items := make([]api.ExportRecord, 0, len(docs))
	for _, d := range docs {
		items = append(items, d.toAPI())
	}
	return items, nil
}

func (s *Store) MarkExpired(ctx context.Context, exportID string) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	_, err = db.Collection(collectionName).UpdateOne(
		ctx,
		bson.M{"exportId": exportID, "status": api.StatusReady},
		bson.M{
			"$set":   bson.M{"status": api.StatusExpired},
			"$unset": bson.M{"objectKey": ""},
		},
	)
	return err
}
