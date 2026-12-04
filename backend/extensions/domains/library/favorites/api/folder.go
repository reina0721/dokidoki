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
	ErrNotFound  = errors.New("favorite folder not found")
	ErrForbidden = errors.New("favorite folder forbidden")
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

type Repository interface {
	Create(ctx context.Context, in CreateFolderInput) (Folder, error)
	ListByOwner(ctx context.Context, q ListQuery) ([]Folder, int64, error)
	Update(ctx context.Context, in UpdateFolderInput) (Folder, error)
	Delete(ctx context.Context, ownerAccountID string, favoriteID int64) error
}
