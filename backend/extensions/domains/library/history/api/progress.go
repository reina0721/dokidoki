package api

import "context"

// PartProgress captures exact float-second playback resume state for one video part.
type PartProgress struct {
	PartID          string
	PositionSeconds float64
	DurationSeconds float64
	Completed       bool
	DeviceID        string
	ClientUpdatedAt int64
	UpdatedAt       int64
}

// PlaybackProgress is the per-video resume state across all parts for one account.
type PlaybackProgress struct {
	AccountID  string
	UID        int64
	VideoUUID  string
	VideoID    int64
	LastPartID string
	Parts      map[string]PartProgress
	UpdatedAt  int64
}

// ProgressSyncInput carries one idempotent playback progress heartbeat ping.
type ProgressSyncInput struct {
	AccountID       string
	UID             int64
	VideoUUID       string
	VideoID         int64
	PartID          string
	PositionSeconds float64
	DurationSeconds float64
	Completed       bool
	DeviceID        string
	ClientUpdatedAt int64
	UpdatedAt       int64
}

// ProgressStore persists and queries per-part float-second playback progress.
type ProgressStore interface {
	SyncProgress(ctx context.Context, in ProgressSyncInput) (PartProgress, bool, error)
	GetProgress(ctx context.Context, accountID, videoUUID string) (PlaybackProgress, bool, error)
	ListProgress(ctx context.Context, accountID string, page, pageSize int) ([]PlaybackProgress, int64, error)
}
