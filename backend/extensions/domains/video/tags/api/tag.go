package api

import (
	"context"
	"errors"
)

var (
	ErrNotFound  = errors.New("tag not found")
	ErrDuplicate = errors.New("tag name already exists")
)

type LocalizedName struct {
	Locale      string
	PrimaryName string
	Aliases     []string
}

type Tag struct {
	TagID         int64
	DefaultLocale string
	Names         []LocalizedName
	DisplayName   string
	DisplayLocale string
	CreatedAt     int64
	UpdatedAt     int64
}

// TagCard is the unnamed struct alias exposed via tags.cards@1 so sibling
// domains (blocking, videos) hydrate tags without cross-domain Go imports.
type TagCard = struct {
	TagID         int64
	DefaultLocale string
	DisplayName   string
}

type Cards interface {
	BatchByIDs(ctx context.Context, tagIDs []int64) (map[int64]TagCard, error)
	BatchTermsByIDs(ctx context.Context, tagIDs []int64) (map[int64][]string, error)
}

type CreateInput struct {
	DefaultLocale string
	Names         []LocalizedName
	Now           int64
}

type UpdateInput struct {
	TagID         int64
	DefaultLocale *string
	Names         []LocalizedName
	Now           int64
}

type SearchQuery struct {
	Query           string
	IDs             []int64
	AcceptedLocales []string
	Page            int
	PageSize        int
}

type Repository interface {
	Create(ctx context.Context, in CreateInput) (Tag, error)
	Update(ctx context.Context, in UpdateInput) (Tag, error)
	Delete(ctx context.Context, tagID int64) error
	Search(ctx context.Context, q SearchQuery) ([]Tag, int64, error)
	GetByID(ctx context.Context, tagID int64, acceptedLocales []string) (Tag, error)
}
