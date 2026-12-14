package datamaintain_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/datamaintain"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
)

func TestMaintenanceSelectionAndServerSeparation(t *testing.T) {
	c := datamaintain.Catalog()
	g, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	wantSelected := slices.Clone(c.Profile.Selected)
	slices.Sort(wantSelected)
	if len(slices.Compact(slices.Clone(wantSelected))) != len(wantSelected) {
		t.Fatalf("datamaintain profile contains duplicate units: %v", wantSelected)
	}
	if len(g.Units) != len(wantSelected) {
		t.Fatalf("resolved %d units, want %d from profile.json", len(g.Units), len(wantSelected))
	}
	run := "system.maintenance.run"
	if g.Providers[run]["maintenance.repair-runner@1"] != "system.datastore.repair-runner" || g.Providers["system.datastore.repair-runner"]["datastore.store@1"] != "system.datastore.coordinator" {
		t.Fatal("maintenance command did not select its own datastore coordinator")
	}
	if g.Providers["system.storage.sync"]["runtimecfg.reader@1"] != "system.controlconfig.store" ||
		g.Providers["system.storage.sync"]["storage.router-mutator@1"] != "system.storage.router" {
		t.Fatal("maintenance must resolve the persisted storage topology before opening data stores")
	}
	bySlot := map[string][]string{}
	for id, u := range g.Units {
		if strings.HasSuffix(id, ".setup") ||
			(strings.HasPrefix(id, "integrations.") && !strings.HasPrefix(id, "integrations.datastore-")) ||
			strings.HasPrefix(id, "system.http.") ||
			strings.HasPrefix(id, "platform.webpolicy") ||
			strings.HasPrefix(id, "platform.sessionguard") {
			t.Fatal("interactive or network delivery component in maintenance profile", id)
		}
		for _, entry := range u.Contributes {
			switch entry.Slot {
			case "runtimecfg.schemas":
				if id != "system.storage.sync" || !slices.Equal(entry.IDs, []string{"system.topology", "system.backup.policy", "system.migrations"}) {
					t.Fatal("unexpected maintenance configuration schema", id, entry.IDs)
				}
				bySlot[entry.Slot] = append(bySlot[entry.Slot], entry.IDs...)
			case "controlconfig.backends":
				if id != "integrations.datastore-mongo.controlconfig-backend" || !slices.Equal(entry.IDs, []string{"mongodb"}) {
					t.Fatal("unexpected maintenance configuration backend", id, entry.IDs)
				}
				bySlot[entry.Slot] = append(bySlot[entry.Slot], entry.IDs...)
			case "maintenance.inspect", "maintenance.repair", "maintenance.retention", "assets.uses", "storage.probes", "storage.probers", "storage.slot-reporters", "datastore.drivers":
				bySlot[entry.Slot] = append(bySlot[entry.Slot], entry.IDs...)
			default:
				t.Fatal("unexpected side effect contribution", entry.Slot)
			}
		}
	}
	for _, slot := range []string{"maintenance.inspect", "maintenance.repair", "maintenance.retention", "runtimecfg.schemas", "controlconfig.backends"} {
		ids := bySlot[slot]
		if len(ids) == 0 {
			t.Fatalf("maintenance slot %s has zero contributors", slot)
		}
		slices.Sort(ids)
		if len(slices.Compact(slices.Clone(ids))) != len(ids) {
			t.Fatalf("maintenance slot %s has duplicate contribution IDs: %v", slot, ids)
		}
	}
	if _, hasInventory := g.Units["domains.assets.inventory"]; hasInventory {
		assetUses := bySlot["assets.uses"]
		slices.Sort(assetUses)
		if len(assetUses) == 0 || len(slices.Compact(slices.Clone(assetUses))) != len(assetUses) {
			t.Fatalf("assets.uses contributions must be non-empty and unique, got %v", assetUses)
		}
	}
	full := serverfull.Catalog().Profile
	for _, id := range c.Profile.Selected {
		if id != "system.config.source" &&
			id != "system.storage.router" &&
			id != "system.storage.sync" &&
			id != "system.controlconfig.store" &&
			id != "system.storage.readiness" &&
			id != "system.datastore.coordinator" &&
			!strings.HasPrefix(id, "integrations.datastore-") &&
			slices.Contains(full.Selected, id) {
			t.Fatal("public server acquired offline maintenance", id)
		}
	}
}
