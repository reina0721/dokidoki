package history

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/watch"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type ProfileCards = store.ProfileCards
type VideoCards = store.VideoCards

type WatchInputs struct {
	Observer telemetry.Observer
	Units    spi.UnitSink
	Mode     WatchMode
	Database dbconn.Connection
}

type Writers struct {
	Watch  api.Recorder
	Merges Writer
}

func BindWatch(in WatchInputs) (result Writers, err error) {
	w := store.NewWriter(in.Database)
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

type FilterSources struct {
	Database dbconn.Connection
	Observer telemetry.Observer
	Profiles ProfileCards
	Videos   VideoCards
}

func BindFilter(in FilterSources) (query Reader, err error) {
	return store.NewFilter(in.Database, in.Observer, in.Profiles, in.Videos), nil
}
