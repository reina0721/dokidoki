package arch_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestGeneratedPrimitivesAcrossInstances(t *testing.T) {
	f := platformCheckout(t, "primitives-replaced")
	source := filepath.Join(f.root, "tests/arch/testdata/primitives")
	for _, p := range []string{"extensions/system/fixtureprimitives", "tests/primitivewire"} {
		if err := testcheckout.Copy(filepath.Join(f.dir, p), filepath.Join(source, p)); err != nil {
			t.Fatal(err)
		}
	}
	f.remove("extensions/system/primitives")
	for _, id := range []string{"serverfull", "serverlite"} {
		file := filepath.Join(f.dir, "extensions/catalog", id, "profile.json")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var profile spi.Profile
		if err := json.Unmarshal(raw, &profile); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"system.primitives.clock", "system.primitives.random"} {
			i := slices.Index(profile.Selected, id)
			if i < 0 {
				t.Fatalf("missing %s", id)
			}
			profile.Selected = slices.Delete(profile.Selected, i, i+1)
		}
		profile.Selected = append(profile.Selected, "system.fixtureprimitives.sources", "system.fixtureprimitives.check")
		slices.Sort(profile.Selected)
		raw, err = json.MarshalIndent(profile, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		writeRemovalFile(t, file, append(raw, '\n'))
		regenerateRemovalProfile(f, id)
		f.catalog("check", id, 0)
	}
	out := f.databaseTest("instance-scoped equivalent bindings, wall-clock rollback, secure entropy failure", "primitivewire")
	if !bytes.Contains(out, []byte("--- PASS: TestSelectedPrimitivesAcrossInstances ")) {
		t.Fatal("isolated replacement test did not run")
	}
}
