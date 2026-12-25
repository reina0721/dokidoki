package api

import (
	"context"
	"errors"
)

const (
	ModeScroll = "scroll"
	ModeTop    = "top"
	ModeBottom = "bottom"

	FontSmall  = "small"
	FontMedium = "medium"
	FontLarge  = "large"

	PoolStandard          = "standard"
	PoolAdvancedScript    = "advanced_script"
	PoolSubtitleProtected = "subtitle_protected"

	MaskFormatSVG     = "svg"
	MaskFormatWebMask = "webmask"

	MaskModeSubtitleSafe   = "subtitle_safe"
	MaskModeCenterPortrait = "center_portrait"
	MaskModeCombined       = "combined"

	BatchActionDelete    = "delete"
	BatchActionProtect   = "protect"
	BatchActionUnprotect = "unprotect"

	JobKindGenerateMask = "danmaku.generate-mask"
)

var (
	ErrVideoNotFound = errors.New("video not found")
	ErrBlocked       = errors.New("danmaku blocked by video author")
	ErrNotFound      = errors.New("danmaku not found")
	ErrForbidden     = errors.New("danmaku action forbidden")
	ErrPoolForbidden = errors.New("danmaku pool permission denied")
	ErrQuotaExceeded = errors.New("danmaku pool quota exceeded")
	ErrInvalidInput  = errors.New("danmaku invalid input")
)

// NormalizePartID returns 1 when partID is omitted or non-positive.
func NormalizePartID(partID int) int {
	if partID <= 0 {
		return 1
	}
	return partID
}

// NormalizePool returns PoolStandard when pool is empty.
func NormalizePool(pool string) string {
	if pool == "" {
		return PoolStandard
	}
	return pool
}

// ValidPool reports whether pool is one of the recognized danmaku pools.
func ValidPool(pool string) bool {
	switch pool {
	case PoolStandard, PoolAdvancedScript, PoolSubtitleProtected:
		return true
	default:
		return false
	}
}

// ScriptSpec describes positioned motion danmaku parameters inside the advanced_script pool.
type ScriptSpec struct {
	X           float64
	Y           float64
	EndX        float64
	EndY        float64
	DurationMs  int
	Opacity     float64
	FontFamily  string
	ZIndex      int
	Anchor      string
	RotationDeg float64
}

type Item struct {
	DanmakuID     string
	VideoUUID     string
	VideoID       int64
	PartID        int
	AccountID     string
	UID           int64
	TimeSeconds   float64
	Text          string
	Color         string
	Mode          string
	FontSize      string
	EnableRainbow bool
	Pool          string
	Script        *ScriptSpec
	UpvoteCount   int64
	ViewerUpvoted bool
	HighWeight    bool
	DayKey        string
	CreatedAt     int64
}

type EmitInput struct {
	VideoRef               string
	PartID                 int
	AccountID              string
	UID                    int64
	TimeSeconds            float64
	Text                   string
	Color                  string
	Mode                   string
	FontSize               string
	EnableRainbow          bool
	Pool                   string
	Script                 *ScriptSpec
	PrivilegedPoolAllowed  bool
	QuotasConfigured       bool
	AdvancedQuotaPerVideo  int
	AdvancedQuotaPerUser   int
	ProtectedQuotaPerVideo int
	StandardPoolLimit      int
	HighUpvoteThreshold    int
	Now                    int64
}

type RangeQuery struct {
	VideoRef            string
	PartID              int
	ViewerAccountID     string
	Pool                string
	FromSeconds         *float64
	ToSeconds           *float64
	Limit               int
	HighUpvoteThreshold int
}

type MigrationReport struct {
	MatchedCount   int64
	ModifiedCount  int64
	RemainingCount int64
}

type UpvoteState struct {
	DanmakuID     string
	UpvoteCount   int64
	ViewerUpvoted bool
}

type MaskKeyframe struct {
	TimeMs int64
	SVG    string
}

type MaskSegment struct {
	SegmentIndex int
	Format       string
	StartMs      int64
	EndMs        int64
	Version      int64
	Keyframes    []MaskKeyframe
	UpdatedAt    int64
}

type UpsertMasksInput struct {
	VideoRef       string
	PartID         int
	ActorAccountID string
	IsAdmin        bool
	Format         string
	ReplaceAll     bool
	Segments       []MaskSegment
	Now            int64
}

type MaskBatchMeta struct {
	VideoUUID    string
	PartID       int
	Version      int64
	SegmentCount int
}

type MaskQuery struct {
	VideoRef string
	PartID   int
	FromMs   *int64
	ToMs     *int64
	Limit    int
}

type MaskList struct {
	VideoUUID string
	PartID    int
	Version   int64
	Segments  []MaskSegment
}

type VideoOwnership struct {
	VideoUUID       string
	VideoID         int64
	AuthorAccountID string
	Published       bool
}

type HistoryDate struct {
	Date  string
	Count int64
}

type HistoryQuery struct {
	VideoRef            string
	PartID              int
	Date                string
	EndOfDayExclusiveMs int64
	ViewerAccountID     string
	Limit               int
	HighUpvoteThreshold int
}

type StudioSearchQuery struct {
	ActorAccountID      string
	VideoRef            string
	PartID              int
	Query               string
	Pool                string
	Page                int
	PageSize            int
	HighUpvoteThreshold int
}

type AdminSearchQuery struct {
	VideoRef            string
	PartID              int
	AuthorUID           *int64
	Query               string
	Pool                string
	Page                int
	PageSize            int
	HighUpvoteThreshold int
}

type BatchActionInput struct {
	ActorAccountID string
	Action         string
	DanmakuIDs     []string
	Now            int64
}

type BatchActionReport struct {
	Action         string
	RequestedCount int
	AffectedCount  int64
	NotFoundIDs    []string
}

type Store interface {
	Emit(ctx context.Context, in EmitInput) (Item, error)
	List(ctx context.Context, q RangeQuery) ([]Item, error)
	Delete(ctx context.Context, danmakuID, actorAccountID string, isAdmin bool, now int64) error
	MigrateLegacyPartIDs(ctx context.Context, limit int) (MigrationReport, error)
	Upvote(ctx context.Context, danmakuID, accountID string, now int64) (UpvoteState, error)
	RemoveUpvote(ctx context.Context, danmakuID, accountID string) (UpvoteState, error)
	UpsertMaskSegments(ctx context.Context, in UpsertMasksInput) (MaskBatchMeta, error)
	ListMaskSegments(ctx context.Context, q MaskQuery) (MaskList, error)
	ResolveVideoOwnership(ctx context.Context, ref, actorAccountID string) (VideoOwnership, error)
	ListHistoryDates(ctx context.Context, videoRef string, partID, limit int) ([]HistoryDate, error)
	ListHistory(ctx context.Context, q HistoryQuery) ([]Item, error)
	SearchStudio(ctx context.Context, q StudioSearchQuery) ([]Item, int64, error)
	BatchAction(ctx context.Context, in BatchActionInput) (BatchActionReport, error)
}
