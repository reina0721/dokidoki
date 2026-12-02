package host_test

import (
	"context"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func TestInstalledInventoryOrderAndOwners(t *testing.T) {
	plan := host.Plan{Edges: []host.Edge{{From: "storage.open", To: "api.listen", Reason: "requires database"}}}
	for _, name := range []string{"api.listen", "storage.open"} {
		u := host.Unit{ID: name}
		reserve := func(_ context.Context, r host.ResourceScope, _ host.TaskScope) error {
			return r.Defer("handle", func(context.Context) error { return nil })
		}
		if name == "storage.open" {
			u.Init = reserve
		} else {
			u.Start = reserve
		}
		plan.Units = append(plan.Units, u)
	}
	app := newApp(t, plan, host.Options{Owners: map[string]string{"api.listen": "api", "storage.open": "storage"}})
	for _, state := range []string{"Bound", "Ready"} {
		if app.State() != state {
			t.Fatalf("host %q, want %q", app.State(), state)
		}
		got := app.Snapshot()
		if len(got) != 2 || got[0].ID != "storage.open" || got[1].ID != "api.listen" || got[0].State != state || got[1].State != state {
			t.Fatalf("inventory %v", got)
		}
		if state == "Bound" {
			if err := app.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := app.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []host.ResourceRecord{
		{Owner: "storage", Node: "storage.open", Phase: "Init", Name: "handle", Status: "released", Sequence: 1},
		{Owner: "api", Node: "api.listen", Phase: "Start", Name: "handle", Status: "released", Sequence: 2},
	}
	if got := app.Resources(); !slices.Equal(got, want) {
		t.Fatalf("diagnostic inventory %v, want %v", got, want)
	}
}
