// Package api defines history's synchronous video-detail writes.
package api

import (
	"context"
	"time"
)

type Recorder interface {
	RecordWatch(ctx context.Context, uuid string, uid, videoID int64, now time.Time) error
	RecordHistory(ctx context.Context, uuid string, uid, videoID int64, now time.Time) error
	RecordHistoryWithTitle(ctx context.Context, uuid string, uid, videoID int64, title string, now time.Time) error
}
