package publication

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"log/slog"
)

type Input struct {
	Title          string `validate:"required"`
	Parts          []Part `validate:"min=1,dive"`
	Image          string `validate:"required"`
	UploaderID     *float64
	Duration       *float64 `validate:"required,ne=0"`
	Description    string
	Category       string `validate:"oneof=anime music otomad tech design game misc"`
	Copyright      string `validate:"required"`
	OriginalAuthor *string
	OriginalLink   *string
	PushToFeed     *bool          `validate:"required"`
	EnsureOriginal *bool          `validate:"required"`
	Tags           []SubmittedTag `validate:"-"`
}
type UploadState uint8

const (
	UploadInvalid UploadState = iota
	UploaderMismatch
	InvalidTags
	MissingActor
	MissingVideoID
	UploadFailed
	Uploaded
)

type UploadResult struct {
	State   UploadState
	VideoID int64
	Err     error
}
type ReviewState uint8

const (
	ReviewInvalid ReviewState = iota
	IndexUnavailable
	InvalidVideoID
	VideoMissing
	ArchiveFailed
	ActorMissing
	ReviewFailed
	Reviewed
)

type ReviewResult struct {
	State    ReviewState
	Decision audit.Outcome
	Remove   bool
	Err      error
}
type QueuePage struct {
	Rows []map[string]any
	Err  error
}
type Validator interface{ ValidDTO(any, ...string) bool }
type Index interface {
	Enabled() bool
	Publish(context.Context, Projection) error
	Delete(context.Context, int64) error
}
type Queue interface {
	PendingVideoList(context.Context) ([]map[string]any, error)
}

// Only the generation opened for this decision may finalize it. Both mutations
// run in the same short transactions as the corresponding business validation.
type Intents interface {
	BeginReview(context.Context, int64, api.ReviewIntent) (int64, error)
	GuardReview(context.Context, int64, int64) error
	ConfirmReview(context.Context, int64, int64) error
	ReviewCommitted(context.Context, int64, int64, string) (bool, error)
	Recheck(context.Context, int64) error
}

type Service struct {
	Audit      audit.Recorder
	Clock      clock.Source
	Writes     Store
	Queue      Queue
	Index      Index
	Validation Validator
	Tags       Snapshots
	NewPartID  func() string
	Log        *slog.Logger
}

func (s Service) PrepareVideoUpload(in *Input) bool {
	if in == nil {
		return false
	}
	missing := -1.0
	if in.UploaderID == nil {
		in.UploaderID = &missing
	}
	if in.Duration == nil {
		in.Duration = &missing
	}
	return s.Validation.ValidDTO(in)
}
