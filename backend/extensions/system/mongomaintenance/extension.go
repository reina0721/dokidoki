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
	return BindMaintenance(Inputs{Units: out, Settings: cfg, Inspections: indexes, Repairs: repairs, Reports: NewReports(), Database: db, Transactor: tx})
}

type Inputs struct {
	Units       spi.UnitSink
	Settings    MaintenanceSettings
	Inspections *Inspections
	Repairs     *Repairs
	Reports     *Reports
	Database    Database
	Transactor  transaction.Transactor
}

func BindMaintenance(in Inputs) error {
	unit, err := maintenance.Job(in.Settings, in.Database, in.Transactor, in.Inspections, in.Repairs, in.Reports, os.Stdout)
	if err != nil {
		return err
	}
	return in.Units.Add(unit)
}
