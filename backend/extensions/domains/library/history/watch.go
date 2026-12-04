package history

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/watch"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"time"
)

type WatchMode string

func LoadWatch(ctx context.Context, s config.Section) (WatchMode, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	const name = "HISTORY_WATCH_MODE"
	v, _ := s.Lookup(name)
	switch v {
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

type Writer interface{ api.Writer }
type WatchInputs struct {
	Observer telemetry.Observer
	Units    spi.UnitSink
	Mode     WatchMode
	Writer   Writer
}

type Writers struct {
	Watch  api.Recorder
	Merges Merges
}

func BindWatch(in WatchInputs) (result Writers, err error) {
	w := in.Writer
	result = Writers{Watch: w, Merges: w}
	const id = "domains.history.watch"
	unit := host.Unit{ID: id}
	if in.Mode != "sync" {
		b := watch.New(w, in.Observer)
		result.Watch = confirmedRecorder{Recorder: w, buffer: b}
		unit = b.Unit(id)
	}
	return result, in.Units.Add(unit)
}
