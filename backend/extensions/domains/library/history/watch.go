package history

import (
	"context"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/watch"
)

type WatchMode string

func LoadWatch(ctx context.Context, s config.Section) (WatchMode, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s == nil {
		return "coalesce", nil
	}
	const name = "HISTORY_WATCH_MODE"
	v, _ := s.Lookup(name)
	switch strings.TrimSpace(v) {
	case "", "coalesce":
		return "coalesce", nil
	case "sync":
		return "sync", nil
	default:
		return "", &config.FieldError{Field: name}
	}
}

type confirmedRecorder struct {
	api.Recorder
	buffer *watch.Buffer
}

func (c confirmedRecorder) RecordWatch(ctx context.Context, uuid string, uid, video int64, now time.Time) error {
	return c.buffer.Record(ctx, watch.Observation{UUID: uuid, UID: uid, Video: video, At: now})
}
