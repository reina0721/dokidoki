package arch_test

import (
	"strings"
	"testing"
)

func TestMaintenanceHostUsesNeutralActions(t *testing.T) {
	root := projectRoot(t)
	out := goOutput(t, root, "list", "-mod=readonly", "-deps", "./extensions/system/maintenance/internal/maintenance", product+"/contracts/infra/maintenance")
	for _, pkg := range strings.Fields(string(out)) {
		if vendorSDK(pkg) || strings.HasSuffix(pkg, "/database/internal/migrations") {
			t.Errorf("maintenance command host depends on native adapter %s", pkg)
		}
	}
	g := readGateInventory(t, root)
	for _, u := range g.declarations() {
		connected := false
		for _, need := range u.Requires {
			switch need.Name {
			case "mongo.maintenance-reader", "mongo.repair-step":
				t.Errorf("%s requires retired maintenance capability %s", u.ID, need.Name)
			case "datastore.store":
				connected = true
			}
		}
		for _, offer := range u.Provides {
			if offer.Name == "mongo.maintenance-reader" || offer.Name == "mongo.repair-step" {
				t.Errorf("%s publishes retired maintenance capability %s", u.ID, offer.Name)
			}
		}
		for _, action := range u.Contributes {
			if strings.HasPrefix(u.ID, "domains.") && strings.HasPrefix(action.Slot, "maintenance.") && !connected {
				t.Errorf("%s must bind its own private maintenance store for %s", u.ID, action.Slot)
			}
		}
	}
}
