package arch_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestMaintenanceHostUsesNeutralActions(t *testing.T) {
	root := projectRoot(t)
	out := goOutput(t, root, "list", "-mod=readonly", "-deps", "./extensions/system/mongomaintenance/internal/maintenance", product+"/contracts/infra/maintenance")
	for _, pkg := range strings.Fields(string(out)) {
		if vendorSDK(pkg) || strings.HasSuffix(pkg, "/mongomaintenance/internal/migrations") {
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
			case "database.connection":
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

func TestDataMaintenanceReplacesRepairOwnerAndLedger(t *testing.T) {
	f := productCheckout(t, "replace-maintenance-repair", false)
	for _, dir := range []string{"extensions/domains/identity/accounts", "extensions/domains/video/comments", "extensions/domains/video/videos", "extensions/system/mongo"} {
		f.remove(dir)
	}
	const command = "cmd/data-maintenance"
	if err := testcheckout.Copy(filepath.Join(f.dir, command), filepath.Join(f.root, command)); err != nil {
		t.Fatal(err)
	}
	if err := testcheckout.Copy(filepath.Join(f.dir, "extensions/system/localrepair"), filepath.Join(f.root, "tests/arch/testdata/repair-action")); err != nil {
		t.Fatal(err)
	}
	writeRemovalProfile(f, "datamaintain", []string{"system.config.source", "system.localrepair", "system.mongomaintenance.run"})
	f.catalog("generate", "datamaintain", 0)
	f.catalog("check", "datamaintain", 0)
	f.startCold()
	exe := filepath.Join(f.binDir, exeName("data-maintenance"))
	f.command("build original command without pool or three sequence owners", "go", []string{"build", "-mod=readonly", "-p=3", "-o", exe, "./" + command}, 0)
	out := f.command("verify a new action through a new local ledger", exe, nil, 0, "MONGO_MAINTENANCE_MODE=verify", "MONGO_MAINTENANCE_REPAIR=fixture.rows", "MONGODB_URI=mongodb://127.0.0.1:1")
	want := []byte("{\"mode\":\"verify\",\"repairs\":[{\"id\":\"fixture.rows\",\"version\":1,\"state\":\"clean\",\"checked\":2,\"pending\":0,\"changed\":0,\"invalid\":0}]}\n")
	if !bytes.Equal(out, want) {
		t.Fatalf("cold CLI returned %q; want %q", out, want)
	}
	writeMatrixEvidence(t, f.data.Case, f.data.Commands)
}
