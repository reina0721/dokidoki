// Package maintenance binds the one-shot data maintenance release.
package maintenance

import (
	"context"
	"os"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/maintenance/internal/maintenance"
)

type MaintenanceSettings = maintenance.Settings
type Inspections = maintenance.Inspections
type Repairs = maintenance.Repairs
type Reports = maintenance.Reports

func NewInspections() *Inspections { return new(Inspections) }
func NewRepairs() *Repairs         { return new(Repairs) }
func NewReports() *Reports         { return new(Reports) }

func Load(ctx context.Context, section config.Section) (MaintenanceSettings, error) {
	return maintenance.Load(ctx, section)
}

type Inputs struct {
	Units            spi.UnitSink
	Settings         MaintenanceSettings
	Inspections      *Inspections
	Repairs          *Repairs
	Reports          *Reports
	Runner           RepairRunner
	Clock            clock.Source
	RestrictToReader func()
}

func BindMaintenance(in Inputs) error {
	unit, err := maintenance.Job(in.Settings, in.Runner, in.Inspections, in.Repairs, in.Reports, in.Clock, os.Stdout)
	if err != nil {
		return err
	}
	if err := in.Units.Add(unit); err != nil {
		return err
	}
	if in.Settings.Mode != "apply" && in.RestrictToReader != nil {
		in.RestrictToReader()
	}
	return nil
}
