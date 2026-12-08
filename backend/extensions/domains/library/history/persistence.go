package history

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/watch"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type ProfileCards = store.ProfileCards
type VideoCards = store.VideoCards

type WatchInputs struct {
	Observer   telemetry.Observer
	Units      spi.UnitSink
	Mode       WatchMode
	Store      datastore.Store
	RuntimeCfg runtimecfg.Reader
}

type Writers struct {
	Watch       api.Recorder
	Merges      Writer
	WatchLater  WatchLaterStore
	Consumption ConsumptionStore
}

func BindWatch(in WatchInputs) (result Writers, err error) {
	w := store.NewWriter(in.Store)
	wl := store.NewWatchLaterRepo(in.Store, in.RuntimeCfg)
	cons := store.NewConsumptionRepo(in.Store)
	result = Writers{
		Watch:       w,
		Merges:      w,
		WatchLater:  wl,
		Consumption: cons,
	}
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
	Store    datastore.Store
	Observer telemetry.Observer
	Profiles ProfileCards
	Videos   VideoCards
}

func BindFilter(in FilterSources) (query Reader, err error) {
	return store.NewFilter(in.Store, in.Observer, in.Profiles, in.Videos), nil
}
