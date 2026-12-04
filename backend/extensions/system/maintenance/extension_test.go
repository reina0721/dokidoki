package maintenance

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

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
	err := BindMaintenance(Inputs{Units: out, Settings: MaintenanceSettings{Mode: "retention", Report: "owner"}, Inspections: NewInspections(), Repairs: NewRepairs(), Reports: scope})
	if err != out.err || out.unit.ID != "system.maintenance.run" || out.unit.Start == nil {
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
	if err := BindMaintenance(Inputs{Units: out, Settings: MaintenanceSettings{Mode: "inspect"}, Inspections: indexes, Repairs: NewRepairs(), Reports: NewReports()}); err != nil {
		t.Fatal("legacy registration acquired report requirements", err)
	}
}

type unusedRunner struct{}

func (unusedRunner) RunRepairs(context.Context, string, []port.Repair) ([]port.RepairResult, error) {
	panic("command invoked during binding")
}

func TestReadMaintenanceTightensSelectedStorageBeforeInit(t *testing.T) {
	for _, mode := range []string{"inspect", "plan", "verify", "retention", "apply"} {
		t.Run(mode, func(t *testing.T) {
			inspections, repairs, reports := NewInspections(), NewRepairs(), NewReports()
			if err := inspections.AddInspection(port.Inspection{ID: "accounts", Version: 1, Inspect: func(context.Context) ([]port.Finding, error) { return nil, nil }}); err != nil {
				t.Fatal(err)
			}
			r, err := port.NewRepair("accounts.uid", 1, strings.Repeat("a", 64), func(port.Checkpoint) bool { return true }, func(_ context.Context, p port.Checkpoint, _ port.Batch) (port.Checkpoint, bool, error) {
				return p, true, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if err = repairs.AddRepair(r); err != nil {
				t.Fatal(err)
			}
			if err = reports.AddReport(port.Retention{ID: "accounts", Version: 1, Count: func(context.Context, time.Time) ([]port.Tally, error) { return nil, nil }}); err != nil {
				t.Fatal(err)
			}
			calls := 0
			in := Inputs{Units: new(capture), Settings: MaintenanceSettings{Mode: mode}, Inspections: inspections, Repairs: repairs, Reports: reports, Runner: unusedRunner{}, RestrictToReader: func() { calls++ }}
			if err = BindMaintenance(in); err != nil {
				t.Fatal(err)
			}
			want := 1
			if mode == "apply" {
				want = 0
			}
			if calls != want {
				t.Fatalf("reader restriction called %d times, want %d", calls, want)
			}
		})
	}
	calls := 0
	err := BindMaintenance(Inputs{Units: new(capture), Settings: MaintenanceSettings{Mode: "inspect"}, Inspections: NewInspections(), Repairs: NewRepairs(), Reports: NewReports(), RestrictToReader: func() { calls++ }})
	if err == nil || calls != 0 {
		t.Fatalf("rejected job changed host policy: calls=%d err=%v", calls, err)
	}
}
