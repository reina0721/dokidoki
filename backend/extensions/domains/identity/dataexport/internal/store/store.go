package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
)

type exportDoc struct {
	ExportID            string `store:"exportId"`
	AccountID           string `store:"accountId"`
	Status              string `store:"status"`
	ObjectKey           string `store:"objectKey,omitempty"`
	FileSizeBytes       int64  `store:"fileSizeBytes,omitempty"`
	ArchivePasswordHint string `store:"archivePasswordHint,omitempty"`
	RequestedAt         int64  `store:"requestedAt"`
	ReadyAt             *int64 `store:"readyAt,omitempty"`
	ExpiresAt           *int64 `store:"expiresAt,omitempty"`
	ErrorCode           string `store:"errorCode,omitempty"`
	CooldownCleared     bool   `store:"cooldownCleared,omitempty"`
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

// Store implements api.Store over the user-data-exports datastore collection.
type Store struct {
	ds    datastore.Store
	clock clock.Source
}

func New(ds datastore.Store, clk clock.Source) *Store {
	return &Store{ds: ds, clock: clk}
}

func (s *Store) store() (datastore.Store, error) {
	if s == nil || s.ds == nil {
		return nil, api.ErrStoreUnavailable
	}
	return s.ds, nil
}

func (s *Store) FindBlockingExport(ctx context.Context, accountID string, sinceMillis int64) (api.ExportRecord, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.ExportRecord{}, false, err
	}
	filter := datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Or(
			datastore.In("status", []string{api.StatusQueued, api.StatusProcessing}),
			datastore.And(
				datastore.Ne("status", api.StatusFailed),
				datastore.Ne("cooldownCleared", true),
				datastore.Gt("requestedAt", sinceMillis),
			),
		),
	)
	var doc exportDoc
	err = ds.Collection(collectionName).FindOne(
		ctx,
		filter,
		datastore.FindOneOptions{Sort: []datastore.SortField{datastore.Desc("requestedAt")}},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ExportRecord{}, false, nil
	}
	if err != nil {
		return api.ExportRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *Store) Create(ctx context.Context, rec api.ExportRecord) error {
	ds, err := s.store()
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
	return ds.Collection(collectionName).InsertOne(ctx, doc)
}

func (s *Store) FindByID(ctx context.Context, exportID string) (api.ExportRecord, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.ExportRecord{}, false, err
	}
	var doc exportDoc
	err = ds.Collection(collectionName).FindOne(ctx, datastore.Eq("exportId", exportID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ExportRecord{}, false, nil
	}
	if err != nil {
		return api.ExportRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *Store) ListByAccount(ctx context.Context, accountID string, skip, limit int64) (api.ListResult, error) {
	ds, err := s.store()
	if err != nil {
		return api.ListResult{}, err
	}
	col := ds.Collection(collectionName)
	filter := datastore.Eq("accountId", accountID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return api.ListResult{}, err
	}
	if total == 0 {
		return api.ListResult{Items: []api.ExportRecord{}, Total: 0}, nil
	}
	var docs []exportDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("requestedAt"), datastore.Desc("exportId")},
			Skip:  skip,
			Limit: limit,
		},
		&docs,
	); err != nil {
		return api.ListResult{}, err
	}
	items := make([]api.ExportRecord, 0, len(docs))
	for _, d := range docs {
		items = append(items, d.toAPI())
	}
	return api.ListResult{Items: items, Total: total}, nil
}

func (s *Store) MarkProcessing(ctx context.Context, exportID string) (bool, error) {
	ds, err := s.store()
	if err != nil {
		return false, err
	}
	res, err := ds.Collection(collectionName).UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("exportId", exportID),
			datastore.In("status", []string{api.StatusQueued, api.StatusProcessing}),
		),
		datastore.NewMutation().
			Set("status", api.StatusProcessing).
			Unset("errorCode"),
		false,
	)
	if err != nil {
		return false, err
	}
	return res.Matched > 0, nil
}

func (s *Store) MarkReady(ctx context.Context, exportID, objectKey string, fileSizeBytes, readyAt, expiresAt int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	_, err = ds.Collection(collectionName).UpdateOne(
		ctx,
		datastore.Eq("exportId", exportID),
		datastore.NewMutation().
			Set("status", api.StatusReady).
			Set("objectKey", objectKey).
			Set("fileSizeBytes", fileSizeBytes).
			Set("readyAt", readyAt).
			Set("expiresAt", expiresAt).
			Unset("errorCode"),
		false,
	)
	return err
}

func (s *Store) MarkFailed(ctx context.Context, exportID, errorCode string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	_, err = ds.Collection(collectionName).UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("exportId", exportID),
			datastore.In("status", []string{api.StatusQueued, api.StatusProcessing}),
		),
		datastore.NewMutation().
			Set("status", api.StatusFailed).
			Set("errorCode", errorCode),
		false,
	)
	return err
}

func (s *Store) ListExpiredReady(ctx context.Context, nowMillis int64, limit int64) ([]api.ExportRecord, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	var docs []exportDoc
	if err := ds.Collection(collectionName).Find(
		ctx,
		datastore.And(
			datastore.Eq("status", api.StatusReady),
			datastore.Lte("expiresAt", nowMillis),
		),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("expiresAt")},
			Limit: limit,
		},
		&docs,
	); err != nil {
		return nil, err
	}
	items := make([]api.ExportRecord, 0, len(docs))
	for _, d := range docs {
		items = append(items, d.toAPI())
	}
	return items, nil
}

func (s *Store) MarkExpired(ctx context.Context, exportID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	_, err = ds.Collection(collectionName).UpdateOne(
		ctx,
		datastore.And(datastore.Eq("exportId", exportID), datastore.Eq("status", api.StatusReady)),
		datastore.NewMutation().
			Set("status", api.StatusExpired).
			Unset("objectKey"),
		false,
	)
	return err
}

func (s *Store) ClearCooldown(ctx context.Context, accountID string, sinceMillis int64) (int64, error) {
	ds, err := s.store()
	if err != nil {
		return 0, err
	}
	res, err := ds.Collection(collectionName).UpdateMany(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Ne("status", api.StatusFailed),
			datastore.Ne("cooldownCleared", true),
			datastore.Gt("requestedAt", sinceMillis),
		),
		datastore.NewMutation().Set("cooldownCleared", true),
	)
	if err != nil {
		return 0, err
	}
	return res.Modified, nil
}
