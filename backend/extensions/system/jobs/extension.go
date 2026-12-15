// Package jobs binds the durable background job queue, worker pools, and recurring scheduler.
package jobs

import (
	"context"
	"errors"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	jobsport "github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/jobs/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/system/jobs/internal/worker"
)

type GeneralSettings = worker.GeneralSettings
type MediaSettings = worker.MediaSettings
type HeavySettings = worker.HeavySettings
type Handlers = worker.Handlers
type Schedules = worker.Schedules

func NewHandlers() *Handlers   { return worker.NewHandlers() }
func NewSchedules() *Schedules { return worker.NewSchedules() }

func LoadGeneralSettings(ctx context.Context, section configport.Section) (GeneralSettings, error) {
	return worker.LoadGeneralSettings(ctx, section)
}

func LoadMediaSettings(ctx context.Context, section configport.Section) (MediaSettings, error) {
	return worker.LoadMediaSettings(ctx, section)
}

func LoadHeavySettings(ctx context.Context, section configport.Section) (HeavySettings, error) {
	return worker.LoadHeavySettings(ctx, section)
}

type SchemaInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("system.jobs.schema requires datastore schema receiver")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type EnqueuerInputs struct {
	Store datastore.Store
	Clock clock.Source
}

func BindEnqueuer(in EnqueuerInputs) (enqueuer jobsport.Enqueuer, err error) {
	if in.Store == nil {
		return nil, errors.New("system.jobs.enqueuer requires datastore.store")
	}
	return store.New(in.Store, in.Clock), nil
}

type GeneralWorkerInputs struct {
	Units     spi.UnitSink
	Settings  GeneralSettings
	Store     datastore.Store
	Clock     clock.Source
	Logger    *slog.Logger
	Observer  telemetry.Observer
	Handlers  *Handlers
	Schedules *Schedules
}

func BindGeneralWorker(in GeneralWorkerInputs) (handlers *Handlers, err error) {
	if in.Units == nil {
		return nil, errors.New("system.jobs.general-worker requires unit sink")
	}
	if in.Store == nil {
		return nil, errors.New("system.jobs.general-worker requires datastore.store")
	}
	backend := store.New(in.Store, in.Clock)
	unit, err := worker.Unit(
		worker.Options{
			UnitID:       "system.jobs.general-worker",
			Queue:        jobsport.QueueGeneral,
			Enabled:      in.Settings.Enabled,
			Concurrency:  in.Settings.Concurrency,
			PollInterval: in.Settings.PollInterval,
		},
		backend,
		in.Handlers,
		in.Schedules,
		in.Clock,
		in.Logger,
		in.Observer,
	)
	if err != nil {
		return nil, err
	}
	if err := in.Units.Add(unit); err != nil {
		return nil, err
	}
	return in.Handlers, nil
}

func BindAttachedMediaWorker(in MediaWorkerInputs) error {
	if in.Units == nil {
		return errors.New("system.jobs.attached-media-worker requires unit sink")
	}
	if in.Store == nil {
		return errors.New("system.jobs.attached-media-worker requires datastore.store")
	}
	backend := store.New(in.Store, in.Clock)
	unit, err := worker.Unit(
		worker.Options{
			UnitID:       "system.jobs.attached-media-worker",
			Queue:        jobsport.QueueMedia,
			Enabled:      in.Settings.Enabled,
			Concurrency:  in.Settings.Concurrency,
			PollInterval: in.Settings.PollInterval,
		},
		backend,
		in.Handlers,
		nil,
		in.Clock,
		in.Logger,
		in.Observer,
	)
	if err != nil {
		return err
	}
	return in.Units.Add(unit)
}

type MediaWorkerInputs struct {
	Units    spi.UnitSink
	Settings MediaSettings
	Store    datastore.Store
	Clock    clock.Source
	Logger   *slog.Logger
	Observer telemetry.Observer
	Handlers *Handlers
}

func BindMediaWorker(in MediaWorkerInputs) error {
	if in.Units == nil {
		return errors.New("system.jobs.media-worker requires unit sink")
	}
	if in.Store == nil {
		return errors.New("system.jobs.media-worker requires datastore.store")
	}
	backend := store.New(in.Store, in.Clock)
	unit, err := worker.Unit(
		worker.Options{
			UnitID:       "system.jobs.media-worker",
			Queue:        jobsport.QueueMedia,
			Enabled:      in.Settings.Enabled,
			Concurrency:  in.Settings.Concurrency,
			PollInterval: in.Settings.PollInterval,
		},
		backend,
		in.Handlers,
		nil,
		in.Clock,
		in.Logger,
		in.Observer,
	)
	if err != nil {
		return err
	}
	return in.Units.Add(unit)
}

type HeavyWorkerInputs struct {
	Units     spi.UnitSink
	Settings  HeavySettings
	Store     datastore.Store
	Clock     clock.Source
	Logger    *slog.Logger
	Observer  telemetry.Observer
	Handlers  *Handlers
	Schedules *Schedules
}

func BindHeavyWorker(in HeavyWorkerInputs) error {
	if in.Units == nil {
		return errors.New("system.jobs.heavy-worker requires unit sink")
	}
	if in.Store == nil {
		return errors.New("system.jobs.heavy-worker requires datastore.store")
	}
	backend := store.New(in.Store, in.Clock)
	unit, err := worker.Unit(
		worker.Options{
			UnitID:       "system.jobs.heavy-worker",
			Queue:        jobsport.QueueHeavy,
			Enabled:      in.Settings.Enabled,
			Concurrency:  in.Settings.Concurrency,
			PollInterval: in.Settings.PollInterval,
		},
		backend,
		in.Handlers,
		in.Schedules,
		in.Clock,
		in.Logger,
		in.Observer,
	)
	if err != nil {
		return err
	}
	return in.Units.Add(unit)
}
