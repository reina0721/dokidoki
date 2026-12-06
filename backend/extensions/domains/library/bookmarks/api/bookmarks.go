package api

import (
	"context"
	"errors"
)

const (
	TargetVideo        = "video"
	TargetPodcast      = "podcast"
	TargetArticle      = "article"
	TargetQA           = "qa"
	TargetPost         = "post"
	TargetMoment       = "moment"
	TargetIllustration = "illustration"
	TargetAnswer       = "answer"

	KindTimestamp = "timestamp"
	KindHighlight = "highlight"

	MaxTagsPerBookmark = 10
)

var (
	ErrNotFound  = errors.New("bookmark not found")
	ErrForbidden = errors.New("bookmark forbidden")
)

func ValidTargetType(t string) bool {
	switch t {
	case TargetVideo, TargetPodcast, TargetArticle, TargetQA, TargetPost, TargetMoment, TargetIllustration, TargetAnswer:
		return true
	default:
		return false
	}
}

func ValidColor(c string) bool {
	switch c {
	case "", "yellow", "green", "blue", "pink", "purple", "orange":
		return true
	}
	if len(c) == 7 && c[0] == '#' {
		for i := 1; i < 7; i++ {
			ch := c[i]
			isHex := (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
			if !isHex {
				return false
			}
		}
		return true
	}
	return false
}

type Bookmark struct {
	BookmarkID    string
	AccountID     string
	UID           int64
	Kind          string
	TargetType    string
	TargetID      string
	WorkTitle     string
	TimeSeconds   *float64
	PartID        string
	ParagraphHash string
	QuoteText     string
	StartOffset   *int
	EndOffset     *int
	Note          string
	Tags          []string
	Color         string
	CreatedAt     int64
	UpdatedAt     int64
}

type TagCount struct {
	Tag   string
	Count int64
}

type CreateInput struct {
	AccountID     string
	UID           int64
	TargetType    string
	TargetID      string
	WorkTitle     string
	TimeSeconds   *float64
	PartID        string
	ParagraphHash string
	QuoteText     string
	StartOffset   *int
	EndOffset     *int
	Note          string
	Tags          []string
	Color         string
	Now           int64
}

type UpdateInput struct {
	BookmarkID       string
	AccountID        string
	WorkTitle        *string
	TimeSecondsSet   bool
	TimeSeconds      *float64
	PartID           *string
	ParagraphHash    *string
	QuoteText        *string
	StartOffsetSet   bool
	StartOffset      *int
	EndOffsetSet     bool
	EndOffset        *int
	Note             *string
	TagsSet          bool
	Tags             []string
	Color            *string
	Now              int64
}

type ListQuery struct {
	AccountID  string
	TargetType string
	TargetID   string
	Tag        string
	Query      string
	Page       int
	PageSize   int
}

type ExportQuery struct {
	AccountID  string
	Tag        string
	TargetType string
	Limit      int
}

type Store interface {
	Create(ctx context.Context, in CreateInput) (Bookmark, error)
	List(ctx context.Context, q ListQuery) ([]Bookmark, int64, error)
	Update(ctx context.Context, in UpdateInput) (Bookmark, error)
	Delete(ctx context.Context, accountID, bookmarkID string) error
	ListTags(ctx context.Context, accountID string) ([]TagCount, error)
	ListForExport(ctx context.Context, q ExportQuery) ([]Bookmark, error)
}
