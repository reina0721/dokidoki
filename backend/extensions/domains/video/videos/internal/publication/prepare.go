package publication

import (
	"context"
	"log/slog"
)

type Input struct {
	Title          string         `json:"title" validate:"required"`
	Parts          []Part         `json:"videoPart" validate:"min=1,dive"`
	Image          string         `json:"image" validate:"required"`
	UploaderID     *float64       `json:"uploaderId"`
	Duration       *float64       `json:"duration" validate:"required,ne=0"`
	Description    string         `json:"description"`
	Category       string         `json:"videoCategory" validate:"oneof=anime music otomad tech design game misc"`
	Copyright      string         `json:"copyright" validate:"required"`
	OriginalAuthor *string        `json:"originalAuthor"`
	OriginalLink   *string        `json:"originalLink"`
	PushToFeed     *bool          `json:"pushToFeed" validate:"required"`
	EnsureOriginal *bool          `json:"ensureOriginal" validate:"required"`
	Tags           []SubmittedTag `json:"videoTagList" validate:"-"`
}
type Reply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	VideoID int64  `json:"videoId,omitempty"`
}
type PendingReply struct {
	Success bool             `json:"success"`
	Message string           `json:"message"`
	Count   int              `json:"videosCount"`
	Videos  []map[string]any `json:"videos"`
}
type Validator interface{ ValidDTO(any, ...string) bool }
type Index interface {
	Enabled() bool
	Put(context.Context, int64, map[string]any) error
	Delete(context.Context, int64) error
}
type Queue interface {
	PendingVideoList(context.Context) ([]map[string]any, error)
}
type Service struct {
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
