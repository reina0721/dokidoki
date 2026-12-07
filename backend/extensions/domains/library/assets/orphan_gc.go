package assets

import (
	"errors"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/gc"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type OrphanGCInputs struct {
	Database   docconn.Connection
	Objects    objectstore.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
	Sources    *SourceRegistry
	Handlers   jobs.HandlerSink
	Schedules  jobs.ScheduleSink
}

func RegisterOrphanGC(in OrphanGCInputs) error {
	if in.Database == nil || in.Objects == nil || in.Handlers == nil || in.Schedules == nil {
		return errors.New("domains.assets.orphan-gc requires database, objects, handlers, and schedules")
	}
	var sources []media.Source
	if in.Sources != nil {
		sources = in.Sources.sources
	}
	sweeper := gc.Sweeper{
		Repo:       store.New(in.Database),
		Objects:    in.Objects,
		Sources:    sources,
		RuntimeCfg: in.RuntimeCfg,
		Clock:      in.Clock,
		Logger:     in.Logger,
	}
	if err := in.Handlers.AddHandler(sweeper.HandlerSpec()); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(gc.ScheduleSpec())
}

type OrphanGCSchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterOrphanGCSchema(in OrphanGCSchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.assets.orphan-gc-schema requires schemas sink")
	}
	return in.Schemas.AddSchema(gc.SchemaSpec())
}
