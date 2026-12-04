package api

import (
	"context"
	"encoding/json"
	"errors"
)

type Part struct {
	Key   string
	ID    *float64 `validate:"required"`
	Title string   `validate:"required"`
	Link  string   `validate:"required"`
}
type TagName = struct {
	ID                string
	Name              string
	IsDefault         *bool
	IsOriginalTagName *bool
}
type TagLanguage = struct {
	ID      string
	Lang    string
	TagName []TagName
}
type TagSnapshot = struct {
	ID           string
	TagID        int64
	TagNameList  []TagLanguage
	EditDateTime int64
}
type Submission struct {
	Title                            string
	Parts                            []Part
	Image                            string
	Duration                         float64
	Description, Category, Copyright string
	PushToFeed, EnsureOriginal       bool
	Tags                             []TagSnapshot
	OriginalAuthor, OriginalLink     *string
	Now                              int64
}

type Change uint8

const (
	Approve Change = iota
	Remove
	Reconcile
)

type IndexSource struct {
	Title, Description, Category, Tags json.RawMessage
	EncodingError                      error
}

type ApplyIndex func(context.Context, IndexSource, bool) error

type PublicationStore interface {
	// ReceiptContext provides a cancellable context for independent intent writes.
	// The result is true when a successful change confirms the outer commit.
	ReceiptContext(context.Context) (context.Context, bool)
	SaveVideoUpload(context.Context, int64, string, Submission) (int64, error)
	ChangeIndex(context.Context, int64, int64, string, Change, ApplyIndex) (changed bool, err error)
}

var (
	ErrActor   = errors.New("video actor missing")
	ErrVideoID = errors.New("video ID unavailable")
	ErrArchive = errors.New("could not save video archive")
)

// Publication records the upload or moderation decision in its owned transaction.
type Publication interface {
	PublicationStore
	NewPartID() string
}
