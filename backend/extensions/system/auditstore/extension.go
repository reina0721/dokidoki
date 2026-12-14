// Package auditstore owns confirmed audit facts and the independent durable retry journal.
package auditstore

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type SchemaInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("system.auditstore.schema requires datastore schema receiver")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type Inputs struct {
	Units      spi.UnitSink
	Settings   Settings
	Store      datastore.Store
	Objects    objectstore.Store
	RuntimeCfg runtimecfg.Reader
	Logger     *slog.Logger
	Observer   telemetry.Observer
	Clock      clock.Source
}

type SinkOutputs struct {
	Sink   audit.Sink
	Reader audit.Reader
}

func BindClock(in Inputs) (out SinkOutputs, err error) {
	if in.Units == nil {
		return SinkOutputs{}, errors.New("system.auditstore.sink requires unit sink")
	}
	storage := store.NewWithClock(in.Settings, in.Logger, in.Observer, in.Clock).
		WithArchiver(in.Objects, quota.BindAsyncPolicy(in.RuntimeCfg))
	unit := host.Unit{ID: "system.auditstore.sink"}
	if in.Store != nil {
		storage.Enable()
		unit.InitBudget = 12 * time.Second
		unit.Init = func(ctx context.Context, resources host.ResourceScope, _ host.TaskScope) error {
			if err := storage.Open(ctx, in.Store); err != nil {
				return err
			}
			if err := resources.Defer("audit journal", func(context.Context) error { return storage.Close() }); err != nil {
				return errors.Join(err, storage.Close())
			}
			return nil
		}
		unit.Start = func(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
			if err := tasks.Go("audit journal writer", false, storage.RunJournal); err != nil {
				return err
			}
			return tasks.Go("audit replay", false, storage.Run)
		}
	}
	if err := in.Units.Add(unit); err != nil {
		return SinkOutputs{}, err
	}
	return SinkOutputs{Sink: storage, Reader: storage}, nil
}
