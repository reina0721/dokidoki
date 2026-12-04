package api

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

type Part struct {
	WireID string
	ID     *float64 `validate:"required"`
	Title  string   `validate:"required"`
	Link   string   `validate:"required"`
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

type ReviewProof struct {
	Identity  string
	Revision  int64
	Published bool
	Uploader  string
	Source    IndexSource
}
type ReviewIntent struct {
	OperationID string
	Publish     bool
	Source      IndexSource
	Identity    string
	Revision    int64
	Actor       string
	UID         int64
	Change      Change
}
type ReviewPlan struct {
	OperationID string
	Proof       ReviewProof
	Generation  int64
	Actor       string
}
type AuthoritativeIndex interface {
	ReadAuthoritative(context.Context, int64) (IndexSource, bool, error)
}
type Records interface {
	AuthoritativeIndex
	AllocateVideoNumber(context.Context) (int64, error)
	InsertSubmission(context.Context, int64, int64, string, Submission) error
	ReadForModeration(context.Context, int64, Change) (ReviewProof, error)
	FinalizeReview(context.Context, int64, ReviewProof, Change, int64, string, time.Time) (bool, error)
}
type PublicationStore interface {
	AuthoritativeIndex
	SaveVideoUpload(context.Context, int64, string, Submission) (int64, error)
	PrepareModeration(context.Context, int64, int64, string, Change) (ReviewPlan, error)
	CommitModeration(context.Context, int64, int64, string, Change, ReviewPlan) (bool, error)
	Recheck(context.Context, int64) error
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
