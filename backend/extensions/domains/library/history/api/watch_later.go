package api

import (
	"context"
	"errors"
)

const (
	TargetArticle      = "article"
	TargetQA           = "qa"
	TargetPost         = "post"
	TargetPodcast      = "podcast"
	TargetLive         = "live"
	TargetMoment       = "moment"
	TargetIllustration = "illustration"
	TargetAnswer       = "answer"

	WatchLaterSortPosition = "position"
	WatchLaterSortAddedAt  = "addedAt"
)

var (
	ErrWatchLaterFull      = errors.New("watch-later queue has reached its maximum capacity")
	ErrConsumptionNotFound = errors.New("consumption progress not found")
)

func ValidWatchLaterTargetType(t string) bool {
	switch t {
	case TargetVideo, TargetArticle, TargetQA, TargetPost, TargetPodcast, TargetLive, TargetMoment, TargetIllustration, TargetAnswer:
		return true
	default:
		return false
	}
}

func ValidConsumptionTargetType(t string) bool {
	switch t {
	case TargetVideo, TargetArticle, TargetQA, TargetPost, TargetPodcast, TargetLive, TargetMoment:
		return true
	default:
		return false
	}
}

type WatchLaterItem struct {
	AccountID  string
	UID        int64
	TargetType string
	TargetID   string
	Position   int64
	Title      string
	Cover      string
	Note       string
	AddedAt    int64
	UpdatedAt  int64
}

type WatchLaterEnqueueInput struct {
	AccountID  string
	UID        int64
	TargetType string
	TargetID   string
	Title      *string
	Cover      *string
	Note       *string
	Now        int64
}

type WatchLaterListQuery struct {
	AccountID  string
	TargetType string
	Sort       string // "position" (ASC) or "addedAt" (DESC)
	Page       int
	PageSize   int
}

type WatchLaterReorderItem struct {
	TargetType string
	TargetID   string
	Position   int64
}

type WatchLaterStore interface {
	Enqueue(ctx context.Context, in WatchLaterEnqueueInput) (WatchLaterItem, bool, error)
	Remove(ctx context.Context, accountID, targetType, targetID string) (bool, error)
	Clear(ctx context.Context, accountID string) error
	List(ctx context.Context, q WatchLaterListQuery) ([]WatchLaterItem, int64, error)
	Reorder(ctx context.Context, accountID string, items []WatchLaterReorderItem, now int64) (int, error)
}

type ConsumptionProgress struct {
	AccountID              string
	UID                    int64
	TargetType             string
	TargetID               string
	ReadPercent            float64
	ParagraphHash          string
	PositionSeconds        float64
	DurationSeconds        float64
	WatchedDurationSeconds float64
	Completed              bool
	Title                  string
	DeviceID               string
	ClientUpdatedAt        int64
	UpdatedAt              int64
}

type ConsumptionSyncInput struct {
	AccountID              string
	UID                    int64
	TargetType             string
	TargetID               string
	ReadPercent            float64
	ParagraphHash          string
	PositionSeconds        float64
	DurationSeconds        float64
	WatchedDurationSeconds float64
	Completed              bool
	Title                  string
	DeviceID               string
	ClientUpdatedAt        int64
	UpdatedAt              int64
}

type ConsumptionListQuery struct {
	AccountID  string
	TargetType string
	Page       int
	PageSize   int
}

type ConsumptionStore interface {
	Sync(ctx context.Context, in ConsumptionSyncInput) (ConsumptionProgress, bool, error)
	Get(ctx context.Context, accountID, targetType, targetID string) (ConsumptionProgress, bool, error)
	List(ctx context.Context, q ConsumptionListQuery) ([]ConsumptionProgress, int64, error)
}
