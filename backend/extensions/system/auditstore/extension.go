// Package auditstore owns confirmed audit facts and the independent durable retry journal.
package auditstore

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/ledger"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Database interface{ Database() *mongo.Database }

func Register(units spi.UnitSink, cfg Settings, db Database, log *slog.Logger, observer telemetry.Observer) (audit.Sink, error) {
	return BindClock(units, cfg, db, log, observer, nil)
}

func BindClock(units spi.UnitSink, cfg Settings, db Database, log *slog.Logger, observer telemetry.Observer, source clock.Source) (audit.Sink, error) {
	storage := ledger.NewWithClock(cfg, log, observer, source)
	unit := host.Unit{ID: "system.auditstore.sink"}
	if cfg.Database != "" {
		unit.InitBudget = 12 * time.Second
		unit.Init = func(ctx context.Context, resources host.ResourceScope, _ host.TaskScope) error {
			if db == nil || log == nil {
				return errors.New("audit storage dependencies unavailable")
			}
			if err := storage.Open(ctx, db.Database()); err != nil {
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
	if err := units.Add(unit); err != nil {
		return nil, err
	}
	return storage, nil
}
