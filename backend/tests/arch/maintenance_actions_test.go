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
	out := goOutput(t, root, "list", "-mod=readonly", "-deps", "-test", "./extensions/system/maintenance", "./extensions/system/maintenance/internal/maintenance", "./extensions/system/maintenance/internal/runner", "./extensions/system/auditstore", "./extensions/system/auditstore/internal/ledger", product+"/contracts/infra/maintenance", product+"/contracts/infra/audit")
	for _, pkg := range strings.Fields(string(out)) {
		if vendorSDK(pkg) || strings.Contains(pkg, "/internal/store/") || adapterRegistration(strings.TrimPrefix(pkg, product+"/")) {
			t.Errorf("neutral maintenance/audit package depends on native adapter %s", pkg)
		}
	}
	g := readGateInventory(t, root)
	for _, u := range g.declarations() {
		for _, need := range u.Requires {
			switch need.Name {
			case "mongo.repair-step", "mongo.maintenance-reader":
				if len(u.Contributes) == 0 {
					t.Errorf("%s: %s receives %s outside a native maintenance contribution", u.file, u.Register, need.Name)
				}
				for _, contribution := range u.Contributes {
					if need.Name == "mongo.repair-step" && contribution.Slot != "maintenance.repair" ||
						need.Name == "mongo.maintenance-reader" && contribution.Slot != "maintenance.inspect" && contribution.Slot != "maintenance.retention" {
						t.Errorf("%s: %s receives %s for unrelated slot %s", u.file, u.Register, need.Name, contribution.Slot)
					}
				}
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
	writeRemovalProfile(f, "datamaintain", []string{"system.config.source", "system.localrepair", "system.maintenance.run"})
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
