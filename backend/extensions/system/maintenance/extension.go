// Package maintenance binds the one-shot data maintenance release.
package maintenance

import (
	"context"
	"os"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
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

type RepairRunner = maintenance.RepairRunner

func Load(ctx context.Context, section config.Section) (MaintenanceSettings, error) {
	return maintenance.Load(ctx, section)
}

type Inputs struct {
	Units       spi.UnitSink
	Settings    MaintenanceSettings
	Inspections *Inspections
	Repairs     *Repairs
	Reports     *Reports
	Runner      RepairRunner
}

func BindMaintenance(in Inputs) error {
	if in.Settings.Disabled {
		return nil
	}
	unit, err := maintenance.Job(in.Settings, in.Runner, in.Inspections, in.Repairs, in.Reports, os.Stdout)
	if err != nil {
		return err
	}
	return in.Units.Add(unit)
}

type ServiceInputs struct {
	Inspections *Inspections
	Repairs     *Repairs
	Reports     *Reports
	Runner      RepairRunner
}

type ServiceOutputs struct {
	Service port.Service
}

func BindService(in ServiceInputs) (out ServiceOutputs, err error) {
	svc, err := maintenance.NewService(in.Runner, in.Inspections, in.Repairs, in.Reports)
	if err != nil {
		return ServiceOutputs{}, err
	}
	return ServiceOutputs{Service: svc}, nil
}
