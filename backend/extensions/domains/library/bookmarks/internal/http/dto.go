package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/api"
)

type CreateBookmarkRequest struct {
	TargetType    string   `json:"targetType"`
	TargetID      string   `json:"targetId"`
	WorkTitle     string   `json:"workTitle,omitempty"`
	TimeSeconds   *float64 `json:"timeSeconds,omitempty"`
	PartID        string   `json:"partId,omitempty"`
	ParagraphHash string   `json:"paragraphHash,omitempty"`
	QuoteText     string   `json:"quoteText,omitempty"`
	StartOffset   *int     `json:"startOffset,omitempty"`
	EndOffset     *int     `json:"endOffset,omitempty"`
	Note          string   `json:"note,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	Color         string   `json:"color,omitempty"`
}

type UpdateBookmarkRequest struct {
	WorkTitle     transport.Optional[string]   `json:"workTitle"`
	TimeSeconds   transport.Optional[float64]  `json:"timeSeconds"`
	PartID        transport.Optional[string]   `json:"partId"`
	ParagraphHash transport.Optional[string]   `json:"paragraphHash"`
	QuoteText     transport.Optional[string]   `json:"quoteText"`
	StartOffset   transport.Optional[int]      `json:"startOffset"`
	EndOffset     transport.Optional[int]      `json:"endOffset"`
	Note          transport.Optional[string]   `json:"note"`
	Tags          transport.Optional[[]string] `json:"tags"`
	Color         transport.Optional[string]   `json:"color"`
}

type BookmarkData struct {
	BookmarkID    string   `json:"bookmarkId"`
	Kind          string   `json:"kind"`
	TargetType    string   `json:"targetType"`
	TargetID      string   `json:"targetId"`
	WorkTitle     string   `json:"workTitle,omitempty"`
	TimeSeconds   *float64 `json:"timeSeconds,omitempty"`
	PartID        string   `json:"partId,omitempty"`
	ParagraphHash string   `json:"paragraphHash,omitempty"`
	QuoteText     string   `json:"quoteText,omitempty"`
	StartOffset   *int     `json:"startOffset,omitempty"`
	EndOffset     *int     `json:"endOffset,omitempty"`
	Note          string   `json:"note,omitempty"`
	Tags          []string `json:"tags"`
	Color         string   `json:"color,omitempty"`
	CreatedAt     string   `json:"createdAt,omitempty"`
	UpdatedAt     string   `json:"updatedAt,omitempty"`
}

type TagCountData struct {
	Tag   string `json:"tag"`
	Count int64  `json:"count"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toBookmarkData(b api.Bookmark) BookmarkData {
	tags := b.Tags
	if tags == nil {
		tags = []string{}
	}
	return BookmarkData{
		BookmarkID:    b.BookmarkID,
		Kind:          b.Kind,
		TargetType:    b.TargetType,
		TargetID:      b.TargetID,
		WorkTitle:     b.WorkTitle,
		TimeSeconds:   b.TimeSeconds,
		PartID:        b.PartID,
		ParagraphHash: b.ParagraphHash,
		QuoteText:     b.QuoteText,
		StartOffset:   b.StartOffset,
		EndOffset:     b.EndOffset,
		Note:          b.Note,
		Tags:          tags,
		Color:         b.Color,
		CreatedAt:     formatMillis(b.CreatedAt),
		UpdatedAt:     formatMillis(b.UpdatedAt),
	}
}
