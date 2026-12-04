// Package auditstore owns durable retry receipts independent of the selected destination.
package auditstore

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/ledger"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Inputs struct {
	Units       spi.UnitSink
	Settings    Settings
	Destination audit.Destination
	Boundary    transaction.Boundary
	Logger      *slog.Logger
	Observer    telemetry.Observer
}

func Bind(in Inputs) (sink audit.Sink, err error) {
	if in.Units == nil || in.Destination == nil || in.Boundary == nil {
		return nil, errors.New("audit storage dependencies unavailable")
	}
	storage := ledger.New(in.Settings, in.Logger, in.Observer, in.Boundary.View)
	if in.Destination.Enabled() && !storage.Enabled() {
		return nil, &config.FieldError{Field: "AUDIT_JOURNAL_PATH"}
	}
	if storage.Enabled() && !in.Destination.Enabled() {
		return nil, errors.New("audit destination is not configured")
	}
	unit := host.Unit{ID: "system.auditstore.sink"}
	if storage.Enabled() {
		unit.InitBudget = 12 * time.Second
		unit.Init = func(ctx context.Context, resources host.ResourceScope, _ host.TaskScope) error {
			id, err := in.Destination.Prepare(ctx)
			if err != nil {
				return err
			}
			if err := in.Boundary.OwnCommit(ctx, in.Destination.RequireJoined); err != nil {
				return err
			}
			if err := storage.Open(in.Destination, id); err != nil {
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
		return nil, err
	}
	return storage, nil
}
