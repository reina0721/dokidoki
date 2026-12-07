// Package jobs binds the durable background job queue, worker pools, and recurring scheduler.
package jobs

import (
	"context"
	"errors"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	jobsport "github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/extensions/internal/sqlconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/jobs/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/system/jobs/internal/worker"
)

type DocConnection = docconn.Connection
type SQLConnection = sqlconn.Connection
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

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	if in.Setups == nil {
		return errors.New("system.jobs.setup requires docstore setup receiver")
	}
	return in.Setups.AddSetup(store.Preparation())
}

type SQLSetupInputs struct {
	Setups sqlconn.Preparations
}

func RegisterSQLSetup(in SQLSetupInputs) error {
	if in.Setups == nil {
		return errors.New("system.jobs.sql-setup requires sqlstore setup receiver")
	}
	return in.Setups.AddSetup(store.SQLPreparation())
}

type EnqueuerInputs struct {
	SQLConnection SQLConnection
	DocConnection DocConnection
	Clock         clock.Source
}

func BindEnqueuer(in EnqueuerInputs) (enqueuer jobsport.Enqueuer, err error) {
	return store.NewMulti(in.SQLConnection, in.DocConnection, in.Clock)
}

type GeneralWorkerInputs struct {
	Units         spi.UnitSink
	Settings      GeneralSettings
	SQLConnection SQLConnection
	DocConnection DocConnection
	Clock         clock.Source
	Logger        *slog.Logger
	Observer      telemetry.Observer
	Handlers      *Handlers
	Schedules     *Schedules
}

func BindGeneralWorker(in GeneralWorkerInputs) error {
	if in.Units == nil {
		return errors.New("system.jobs.general-worker requires unit sink")
	}
	backend, err := store.NewMulti(in.SQLConnection, in.DocConnection, in.Clock)
	if err != nil {
		return err
	}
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
		return err
	}
	return in.Units.Add(unit)
}

type MediaWorkerInputs struct {
	Units         spi.UnitSink
	Settings      MediaSettings
	SQLConnection SQLConnection
	DocConnection DocConnection
	Clock         clock.Source
	Logger        *slog.Logger
	Observer      telemetry.Observer
	Handlers      *Handlers
}

func BindMediaWorker(in MediaWorkerInputs) error {
	if in.Units == nil {
		return errors.New("system.jobs.media-worker requires unit sink")
	}
	backend, err := store.NewMulti(in.SQLConnection, in.DocConnection, in.Clock)
	if err != nil {
		return err
	}
	unit, err := worker.Unit(
		worker.Options{
			UnitID:       "system.jobs.media-worker",
			Queue:        jobsport.QueueMedia,
			Enabled:      true,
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
	Units         spi.UnitSink
	Settings      HeavySettings
	SQLConnection SQLConnection
	DocConnection DocConnection
	Clock         clock.Source
	Logger        *slog.Logger
	Observer      telemetry.Observer
	Handlers      *Handlers
	Schedules     *Schedules
}

func BindHeavyWorker(in HeavyWorkerInputs) error {
	if in.Units == nil {
		return errors.New("system.jobs.heavy-worker requires unit sink")
	}
	backend, err := store.NewMulti(in.SQLConnection, in.DocConnection, in.Clock)
	if err != nil {
		return err
	}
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
