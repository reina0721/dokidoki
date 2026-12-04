package sqlite

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/store/sqlite"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = sqlitestore.Settings
type Database = sqlitestore.Database
type Setups = sqlitestore.Setups
type Inputs struct {
	Units    spi.UnitSink
	Settings Settings
	Database Database
	Clock    clock.Source
}

func Load(ctx context.Context, s config.Section) (Settings, error) { return sqlitestore.Parse(ctx, s) }
func Bind(in Inputs) (destination audit.Destination, err error) {
	d := &sqlitestore.Destination{Config: in.Settings, DB: in.Database, Clock: in.Clock}
	unit := host.Unit{ID: "system.auditstore.adapter.sqlite.destination"}
	if d.Enabled() {
		unit.Start = func(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
			return tasks.Go("expire audit facts", false, d.RunRetention)
		}
	}
	if err := in.Units.Add(unit); err != nil {
		return nil, err
	}
	return d, nil
}
func Schema(setups Setups) error { return sqlitestore.Schema(setups) }
