package mongomaintenance

import (
	"context"
	"errors"
	"testing"
	"time"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type unstarted struct{}

func (unstarted) Database() *mongo.Database { panic("registration accessed MongoDB before init") }
func (unstarted) Within(context.Context, func(context.Context) error) error {
	panic("registration ran a transaction")
}

type capture struct {
	unit host.Unit
	err  error
}

func (c *capture) Add(u host.Unit) error { c.unit = u; return c.err }

func TestRegistrationSealsOnlySelectedOwnersBeforeStart(t *testing.T) {
	scope := NewReports()
	selection := port.Retention{ID: "owner", Version: 1, Count: func(context.Context, time.Time) ([]port.Tally, error) { return nil, nil }}
	if err := scope.AddReport(selection); err != nil {
		t.Fatal(err)
	}
	other := NewReports()
	if err := other.AddReport(selection); err != nil {
		t.Fatal("per-release registry leaked", err)
	}
	out := &capture{err: errors.New("test sink refused unit")}
	err := BindMaintenance(Inputs{Units: out, Settings: MaintenanceSettings{Mode: "retention", Report: "owner"}, Inspections: NewInspections(), Repairs: NewRepairs(), Reports: scope, Database: unstarted{}, Transactor: unstarted{}})
	if err != out.err || out.unit.ID != "system.mongomaintenance.run" || out.unit.Start == nil {
		t.Fatal("owner or sink result changed", err)
	}
	selection.ID = "another"
	if err := scope.AddReport(selection); err == nil {
		t.Fatal("retained sink mutated registered report")
	}
	if err := other.AddReport(selection); err != nil {
		t.Fatal("unrelated release sealed early")
	}
	indexes := NewInspections()
	if err := indexes.AddInspection(port.Inspection{ID: "original", Version: 1, Inspect: func(context.Context) ([]port.Finding, error) { return nil, nil }}); err != nil {
		t.Fatal(err)
	}
	out.err = nil
	if err := RegisterMaintenance(out, MaintenanceSettings{Mode: "inspect"}, indexes, NewRepairs(), unstarted{}, unstarted{}); err != nil {
		t.Fatal("legacy registration acquired report requirements", err)
	}
}
