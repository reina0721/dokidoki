// Package mongomaintenance binds the one-shot data maintenance release.
package mongomaintenance

import (
	"context"
	"os"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongomaintenance/internal/maintenance"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type MaintenanceSettings = maintenance.Settings
type Inspections = maintenance.Inspections
type Repairs = maintenance.Repairs
type Reports = maintenance.Reports

func NewInspections() *Inspections { return new(Inspections) }
func NewRepairs() *Repairs         { return new(Repairs) }
func NewReports() *Reports         { return new(Reports) }

type Database interface{ Database() *mongo.Database }

func Load(ctx context.Context, section config.Section) (MaintenanceSettings, error) {
	return maintenance.Load(ctx, section)
}

func RegisterMaintenance(out spi.UnitSink, cfg MaintenanceSettings, indexes *Inspections, repairs *Repairs, db Database, tx transaction.Transactor) error {
	return BindMaintenance(out, cfg, indexes, repairs, NewReports(), db, tx)
}
func BindMaintenance(out spi.UnitSink, cfg MaintenanceSettings, indexes *Inspections, repairs *Repairs, reports *Reports, db Database, tx transaction.Transactor) error {
	unit, err := maintenance.Job(cfg, db, tx, indexes, repairs, reports, os.Stdout)
	if err != nil {
		return err
	}
	return out.Add(unit)
}
