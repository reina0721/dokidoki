package api

import (
	"context"
	"errors"
)

const (
	StatusQueued     = "queued"
	StatusProcessing = "processing"
	StatusReady      = "ready"
	StatusFailed     = "failed"
	StatusExpired    = "expired"
)

var (
	ErrNotFound         = errors.New("data export not found")
	ErrNotReady         = errors.New("data export is not ready")
	ErrFailed           = errors.New("data export failed")
	ErrExpired          = errors.New("data export has expired")
	ErrInvalidExportID  = errors.New("invalid data export identifier")
	ErrStoreUnavailable = errors.New("data export store unavailable")
)

// ExportRecord tracks the lifecycle of one personal data archive export request.
type ExportRecord struct {
	ExportID            string
	AccountID           string
	Status              string
	ObjectKey           string
	FileSizeBytes       int64
	ArchivePasswordHint string
	RequestedAt         int64
	ReadyAt             *int64
	ExpiresAt           *int64
	ErrorCode           string
}

// ListResult holds one page of export records ordered newest first.
type ListResult struct {
	Items []ExportRecord
	Total int64
}

// Store defines the persistence contract owned by domains.dataexport.
type Store interface {
	FindBlockingExport(ctx context.Context, accountID string, sinceMillis int64) (ExportRecord, bool, error)
	Create(ctx context.Context, rec ExportRecord) error
	FindByID(ctx context.Context, exportID string) (ExportRecord, bool, error)
	ListByAccount(ctx context.Context, accountID string, skip, limit int64) (ListResult, error)
	MarkProcessing(ctx context.Context, exportID string) (bool, error)
	MarkReady(ctx context.Context, exportID, objectKey string, fileSizeBytes, readyAt, expiresAt int64) error
	MarkFailed(ctx context.Context, exportID, errorCode string) error
	ListExpiredReady(ctx context.Context, nowMillis int64, limit int64) ([]ExportRecord, error)
	MarkExpired(ctx context.Context, exportID string) error
	ClearCooldown(ctx context.Context, accountID string, sinceMillis int64) (int64, error)
}
