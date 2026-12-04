package arch_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestOfflineCommandAcceptsIndependentReadActionsWithoutDomains(t *testing.T) {
	f := platformCheckout(t, "maintenance-read-action-replacement")
	copyFile := func(src, dst string) {
		t.Helper()
		content, err := os.ReadFile(filepath.Join(f.root, src))
		if err != nil {
			t.Fatal(err)
		}
		writeRemovalFile(t, filepath.Join(f.dir, dst), content)
	}
	copyFile("cmd/data-maintenance/main.go", "cmd/data-maintenance/main.go")
	const profile = "datamaintain"
	native := string(f.command("native maintenance dependencies", "go", []string{"list", "-deps", "./cmd/data-maintenance"}, 0))
	if !strings.Contains(native, product+"/extensions/domains/library/history/adapters/mongo\n") {
		t.Fatal("native history action missing from the control")
	}
	content, err := os.ReadFile(filepath.Join(f.dir, "extensions/catalog/datamaintain/profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var release spi.Profile
	if err := json.Unmarshal(content, &release); err != nil {
		t.Fatal(err)
	}
	f.remove("extensions/domains")
	regenerateRemovalProfile(f, profile)
	if diagnostic := f.catalog("check", profile, 1); !strings.Contains(diagnostic, "domains.history.adapter.mongo.index-inspections") {
		t.Fatal("deleted native action escaped profile validation")
	}
	copyFile("tests/arch/testdata/maintenanceactions/extension.json", "extensions/platform/papertrail/extension.json")
	copyFile("tests/arch/testdata/maintenanceactions/extension.go.txt", "extensions/platform/papertrail/extension.go")
	selected := []string{"platform.papertrail.reads"}
	for _, id := range release.Selected {
		if strings.HasPrefix(id, "system.") && id != "system.mongo.maintenance-reader" {
			selected = append(selected, id)
		}
	}
	writeRemovalProfile(f, profile, selected)
	regenerateRemovalProfile(f, profile)
	f.catalog("check", profile, 0)
	f.startCold()
	exe := f.binary("data-maintenance")
	deps := f.command("independent maintenance dependencies", "go", []string{"list", "-deps", "./cmd/data-maintenance"}, 0)
	binary, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	needle := []byte(product + "/extensions/domains/")
	if bytes.Contains(deps, needle) || bytes.Contains(binary, needle) {
		t.Fatal("deleted owners still linked into the replacement")
	}
	_, db := mongotest.MongoDatabase(t, 0)
	for _, mode := range []string{"inspect", "retention"} {
		cmd := isolatedCommand(t, f.dir, exe)
		cmd.Env = append(testcheckout.RuntimeEnv(), "MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME="+db.Name(), "MONGO_MAINTENANCE_MODE="+mode)
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Run(); err != nil {
			t.Fatal(mode, err)
		}
		want := `{"mode":"inspect","inspections":[{"id":"papertrail.gap","class":"missing","count":2}]}` + "\n"
		if mode == "retention" {
			var report struct{ AsOf string }
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if _, err := time.Parse(time.RFC3339Nano, report.AsOf); err != nil {
				t.Fatal("replacement did not receive a reporting instant")
			}
			want = `{"mode":"retention","asOf":"` + report.AsOf + `","retention":[{"owner":"papertrail","view":"receipts","class":"closed","count":5}]}` + "\n"
		}
		if out.String() != want {
			t.Fatalf("%s returned unexpected entity %q", mode, out.String())
		}
	}
}
