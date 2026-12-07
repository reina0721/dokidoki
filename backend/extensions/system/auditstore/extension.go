// Package auditstore owns confirmed audit facts and the independent durable retry journal.
package auditstore

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/extensions/internal/sqlconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type DocConnection = docconn.Connection
type SQLConnection = sqlconn.Connection

type Inputs struct {
	Units         spi.UnitSink
	Settings      Settings
	SQLConnection SQLConnection
	DocConnection DocConnection
	Logger        *slog.Logger
	Observer      telemetry.Observer
	Clock         clock.Source
}

type SinkOutputs struct {
	Sink   audit.Sink
	Reader audit.Reader
}

func BindClock(in Inputs) (out SinkOutputs, err error) {
	storage := store.NewWithClock(in.Settings, in.Logger, in.Observer, in.Clock)
	unit := host.Unit{ID: "system.auditstore.sink"}
	useSQL := in.SQLConnection != nil
	useDoc := !useSQL && in.Settings.Database != ""
	if useSQL {
		storage.EnableSQL()
	}
	if useSQL || useDoc {
		unit.InitBudget = 12 * time.Second
		unit.Init = func(ctx context.Context, resources host.ResourceScope, _ host.TaskScope) error {
			if in.Logger == nil {
				return errors.New("audit storage logger unavailable")
			}
			if useSQL {
				if err := storage.OpenSQL(ctx, in.SQLConnection); err != nil {
					return err
				}
			} else {
				if in.DocConnection == nil {
					return errors.New("audit document store connection unavailable")
				}
				if err := storage.Open(ctx, in.DocConnection); err != nil {
					return err
				}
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
