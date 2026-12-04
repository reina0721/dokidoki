package editions_test

import (
	"maps"
	"path/filepath"
	"testing"
)

func checkLibraryInventory(t *testing.T, edition string, env []string) {
	t.Helper()
	bin := buildEditionCommand(t, edition, "data-maintenance", "datamaintain", filepath.Join("testdata", edition, "library-maintenance.json"), []string{"extensions/domains/library/assets", "extensions/domains/library/assets/adapters/" + edition})
	env = append(append([]string{}, env...), "MAINTENANCE_MODE=retention", "MAINTENANCE_REPORT=assets")
	if edition == "sqlite" {
		env = append(env, "SQLITE_MODE=reader")
	}
	var previous map[string]int64
	for range 2 {
		report, code := startMaintenance(t, bin, "retention", env).wait(t)
		if code != 0 || report.Failure != "" {
			t.Fatalf("asset inventory exited %d with %q", code, report.Failure)
		}
		tally := map[string]int64{}
		for _, v := range report.Retention {
			if v.Owner != "assets" {
				t.Fatal("unexpected report owner", v.Owner)
			}
			if v.Class == "oldest-pending-age-seconds" {
				continue
			}
			key := v.View + "/" + v.Class
			if _, duplicate := tally[key]; duplicate {
				t.Fatal("repeated inventory class", key)
			}
			tally[key] = v.Count
		}
		// Every owner was scanned, even when no video cover or stream was attached.
		for _, owner := range []string{"profiles", "groups", "videos"} {
			if _, ok := tally[owner+"/scanned-slots"]; !ok {
				t.Fatal("missing inventory", owner)
			}
		}
		if tally["profiles/scanned-slots"] < 1 || tally["media-asset-reservations/issued"] < 3 || tally["media-asset-references/pending"] < 1 {
			t.Fatal("library writes missing from reopened operator", tally)
		}
		if previous != nil && !maps.Equal(previous, tally) {
			t.Fatalf("inventory changed between read-only processes: %v, %v", previous, tally)
		}
		previous = tally
	}
}
