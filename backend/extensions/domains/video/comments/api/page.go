package api

import (
	"context"
	"errors"
)

const (
	VoteUp   = "up"
	VoteDown = "down"
)

var (
	ErrVideoNotFound = errors.New("video not found")
	ErrNotFound      = errors.New("comment not found")
	ErrForbidden     = errors.New("comment operation forbidden")
	ErrBlocked       = errors.New("commenting blocked by video author")
)

type Comment struct {
	CommentID       string
	VideoUUID       string
	VideoID         int64
	Floor           int64
	AuthorAccountID string
	AuthorUID       int64
	AuthorUsername  string
	AuthorNickname  string
	AuthorAvatar    string
	Text            string
	Upvotes         int64
	Downvotes       int64
	ViewerVote      string
	CreatedAt       int64
	UpdatedAt       int64
}

type CreateInput struct {
	VideoRef        string
	AuthorAccountID string
	AuthorUID       int64
	Text            string
	Now             int64
}

type ListQuery struct {
	VideoRef        string
	ViewerAccountID string
	Page            int
	PageSize        int
	SortBy          string
	SortOrder       string
}

type VoteSummary struct {
	CommentID  string
	Upvotes    int64
	Downvotes  int64
	ViewerVote string
}

type Store interface {
	Create(ctx context.Context, in CreateInput) (Comment, error)
	List(ctx context.Context, q ListQuery) ([]Comment, int64, error)
	Delete(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error
	Vote(ctx context.Context, commentID, accountID string, direction string, now int64) (VoteSummary, error)
	RemoveVote(ctx context.Context, commentID, accountID string) error
}
