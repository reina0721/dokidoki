package api

import (
	"context"
	"errors"
)

const (
	VisibilityPublic  = "public"
	VisibilityPrivate = "private"
)

var (
	ErrNotFound          = errors.New("favorite folder not found")
	ErrForbidden         = errors.New("favorite folder forbidden")
	ErrVideoNotFound     = errors.New("video not found")
	ErrTargetNotFound    = errors.New("target user not found")
	ErrPrivacyRestricted = errors.New("favorite folders are private")
)

type Folder struct {
	FavoriteID     int64
	OwnerAccountID string
	OwnerUID       int64
	Title          string
	Description    string
	Cover          string
	Visibility     string
	CreatedAt      int64
	UpdatedAt      int64
}

type FavoriteVideo struct {
	FavoriteID      int64
	VideoUUID       string
	VideoID         int64
	Title           string
	Cover           string
	Duration        float64
	AuthorAccountID string
	AuthorUID       int64
	AddedAt         int64
}

type CreateFolderInput struct {
	OwnerAccountID string
	OwnerUID       int64
	Title          string
	Description    string
	Cover          string
	Visibility     string
	Now            int64
}

type UpdateFolderInput struct {
	FavoriteID     int64
	OwnerAccountID string
	Title          *string
	Description    *string
	Cover          *string
	Visibility     *string
	Now            int64
}

type ListQuery struct {
	OwnerAccountID string
	Page           int
	PageSize       int
	SortBy         string
	SortOrder      string
}

type PublicListQuery struct {
	TargetUID       int64
	ViewerAccountID string
	Page            int
	PageSize        int
	SortBy          string
	SortOrder       string
}

type Repository interface {
	Create(ctx context.Context, in CreateFolderInput) (Folder, error)
	ListByOwner(ctx context.Context, q ListQuery) ([]Folder, int64, error)
	ListPublicByUID(ctx context.Context, q PublicListQuery) ([]Folder, int64, error)
	Update(ctx context.Context, in UpdateFolderInput) (Folder, error)
	Delete(ctx context.Context, ownerAccountID string, favoriteID int64) error
	AddVideo(ctx context.Context, ownerAccountID string, favoriteID int64, videoRef string, now int64) (FavoriteVideo, error)
	RemoveVideo(ctx context.Context, ownerAccountID string, favoriteID int64, videoRef string, now int64) error
	ListVideos(ctx context.Context, viewerAccountID string, favoriteID int64, page, pageSize int) ([]FavoriteVideo, int64, error)
}
