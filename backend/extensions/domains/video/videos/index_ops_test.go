package videos

import (
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"testing"
)

type indexOpsUnits struct{}

func (indexOpsUnits) Add(host.Unit) error { return nil }
func TestReadOnlyIndexActionsRestrictBeforeOpeningStorage(t *testing.T) {
	for _, action := range []string{"status", "manual", "inventory", "replay"} {
		calls := 0
		cfg := IndexOpsSettings{Action: action}
		if action == "replay" {
			cfg.ID = 7
		}
		e := BindIndexOps(IndexOpsInputs{Units: indexOpsUnits{}, Settings: cfg, IndexIntents: struct{ IndexOperator }{}, Inventory: struct{ IndexInventory }{}, RestrictToReader: func() { calls++ }})
		want := 0
		if action == "status" || action == "manual" {
			want = 1
		}
		if e != nil || calls != want {
			t.Fatal(action, calls, e)
		}
	}
}
