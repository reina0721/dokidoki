package api

import (
	"context"
	"errors"
)

const (
	StatusPending   = "pending"
	StatusPublished = "published"
	StatusRejected  = "rejected"
)

var (
	ErrNotFound         = errors.New("video not found")
	ErrForbidden        = errors.New("video operation forbidden")
	ErrAlreadyPublished = errors.New("video already published")
	ErrVideoIDTaken     = errors.New("video id already taken")
	ErrInvalidVideoID   = errors.New("invalid video id")
)

// ResolvedVideo is the unnamed struct alias exposed via videos.resolver@1 so
// votes, comments, danmaku, and favorites resolve {videoRef} without importing videos/api.
type ResolvedVideo = struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Published       bool
}

type Resolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

// VideoCard is the unnamed struct alias exposed via videos.cards@1.
type VideoCard = struct {
	VideoUUID       string
	VideoID         int64
	Title           string
	Cover           string
	Duration        float64
	AuthorAccountID string
	AuthorUID       int64
}

type Cards interface {
	BatchByRefs(ctx context.Context, refs []string) (map[string]VideoCard, error)
}

type VideoPart struct {
	PartID   int
	Title    string
	Link     string
	Duration float64
}

type Video struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	Status          string
	RejectReason    string
	Title           string
	Description     string
	Cover           string
	Category        string
	Copyright       string
	OriginalAuthor  string
	OriginalLink    string
	Duration        float64
	TagIDs          []int64
	Parts           []VideoPart
	AuthorAccountID string
	AuthorUID       int64
	WatchedCount    int64
	UploadedAt      int64
	UpdatedAt       int64
}

type CreateDraftInput struct {
	AuthorAccountID string
	AuthorUID       int64
	Title           string
	Description     string
	Cover           string
	Category        string
	Copyright       string
	OriginalAuthor  string
	OriginalLink    string
	Duration        float64
	TagIDs          []int64
	Parts           []VideoPart
	Now             int64
}

type UpdateVideoInput struct {
	VideoUUID      string
	ActorAccountID string
	Title          *string
	Description    *string
	Cover          *string
	Category       *string
	Copyright      *string
	OriginalAuthor *string
	OriginalLink   *string
	Duration       *float64
	TagIDs         *[]int64
	Parts          *[]VideoPart
	Now            int64
}

type ApproveInput struct {
	VideoUUID     string
	AssignVideoID *int64
	EditorID      string
	Now           int64
}

type RejectInput struct {
	VideoUUID string
	Reason    string
	EditorID  string
	Now       int64
}

type ListQuery struct {
	AuthorUID      *int64
	TagIDs         []int64
	CandidateIDs   []int64
	BlockedAuthors []string
	BlockedTags    []int64
	Page           int
	PageSize       int
	SortBy         string
	SortOrder      string
}

type Store interface {
	CreateDraft(ctx context.Context, in CreateDraftInput) (Video, error)
	UpdateVideo(ctx context.Context, in UpdateVideoInput) (Video, error)
	ApproveDraft(ctx context.Context, in ApproveInput) (Video, error)
	RejectDraft(ctx context.Context, in RejectInput) (Video, error)
	DeleteByUUID(ctx context.Context, videoUUID, actorAccountID string, isAdmin bool, now int64) (int64, error)
	GetByRef(ctx context.Context, ref string, includePending bool) (Video, error)
	ListPublished(ctx context.Context, q ListQuery) ([]Video, int64, error)
	ListPending(ctx context.Context, page, pageSize int) ([]Video, int64, error)
	ListByAuthor(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]Video, int64, error)
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
	BatchByRefs(ctx context.Context, refs []string) (map[string]VideoCard, error)
}
