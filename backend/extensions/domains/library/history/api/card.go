package api

import "context"

const (
	TargetVideo = "video"
	TargetPhoto = "photo"
)

type Entry struct {
	AccountID   string
	UID         int64
	TargetType  string
	TargetID    string
	Anchor      string
	Title       string
	Image       string
	Duration    float64
	Uploader    string
	UploaderUID int64
	UpdatedAt   int64
}

type UpsertInput struct {
	AccountID  string
	UID        int64
	TargetType string
	TargetID   string
	Anchor     *string
	Title      *string
	Now        int64
}

type ListQuery struct {
	AccountID  string
	TargetType string
	Query      string
	Page       int
	PageSize   int
}

type Writer interface {
	Upsert(ctx context.Context, in UpsertInput) (Entry, error)
	DeleteEntry(ctx context.Context, accountID, targetType, targetID string) error
	ClearAll(ctx context.Context, accountID string) error
}

type Reader interface {
	List(ctx context.Context, q ListQuery) ([]Entry, int64, error)
}
