package history

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/watch"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type ProfileCards = store.ProfileCards
type VideoCards = store.VideoCards

type WatchInputs struct {
	Observer     telemetry.Observer
	Units        spi.UnitSink
	Mode         WatchMode
	Database     docconn.Connection
	Transactions transaction.Transactor
	RuntimeCfg   runtimecfg.Reader
}

type Writers struct {
	Watch       api.Recorder
	Merges      Writer
	WatchLater  WatchLaterStore
	Consumption ConsumptionStore
}

func BindWatch(in WatchInputs) (result Writers, err error) {
	w := store.NewWriter(in.Database)
	wl := store.NewWatchLaterRepo(in.Database, in.Transactions, in.RuntimeCfg)
	cons := store.NewConsumptionRepo(in.Database)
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
	Database docconn.Connection
	Observer telemetry.Observer
	Profiles ProfileCards
	Videos   VideoCards
}

func BindFilter(in FilterSources) (query Reader, err error) {
	return store.NewFilter(in.Database, in.Observer, in.Profiles, in.Videos), nil
}
