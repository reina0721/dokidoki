package compat_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

// TestServerfullDatabaseSetupContributionsAreCompleteAndUnique verifies open-ended
// datastore.schemas invariants without locking a closed-world list of domain names:
//  1. Every selected datastore.schemas contribution ID is unique and hosted by system.datastore.coordinator.
//  2. Core baseline schemas (accounts, assets, rbac, video-management) remain present.
//  3. Any domain leaf on disk that has at least one unit selected in serverfull AND declares
//     a datastore.schemas contributor unit must also have that setup unit selected in serverfull.
func TestServerfullDatabaseSetupContributionsAreCompleteAndUnique(t *testing.T) {
	catalog := serverfull.Catalog()
	graph, err := assemble.Resolve(catalog.Profile, catalog.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	if got := graph.Hosts["datastore.schemas@1"]; got != "system.datastore.coordinator" {
		t.Fatalf("datastore.schemas@1 host = %q, want system.datastore.coordinator", got)
	}
	selected := make(map[string]bool, len(catalog.Profile.Selected))
	for _, id := range catalog.Profile.Selected {
		selected[id] = true
	}

	seen := map[string]string{}
	var got []string
	for id, u := range graph.Units {
		for _, c := range u.Contributes {
			if c.Slot != "datastore.schemas" {
				continue
			}
			for _, setupID := range c.IDs {
				if prev, dup := seen[setupID]; dup {
					t.Errorf("duplicate datastore.schemas contribution %q from both %s and %s", setupID, prev, id)
				}
				seen[setupID] = id
				got = append(got, setupID)
			}
		}
	}
	for _, baseline := range []string{"accounts", "assets", "rbac", "video-management"} {
		if seen[baseline] == "" {
			t.Errorf("serverfull missing baseline datastore.schemas contribution %q (got %v)", baseline, got)
		}
	}

	manifests, err := filepath.Glob(filepath.Join("..", "..", "extensions", "domains", "*", "*", "extension.json"))
	if err != nil || len(manifests) == 0 {
		t.Fatalf("discover domain manifests: %v", err)
	}
	for _, path := range manifests {
		var m spi.Manifest
		if err := manifestfile.Read(path, &m); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		leafSelected := false
		var setupUnits []string
		for _, u := range m.Units {
			if selected[u.ID] {
				leafSelected = true
			}
			for _, c := range u.Contributes {
				if c.Slot == "datastore.schemas" {
					setupUnits = append(setupUnits, u.ID)
				}
			}
		}
		if !leafSelected {
			continue
		}
		for _, setupUnit := range setupUnits {
			if !selected[setupUnit] {
				t.Errorf("%s is selected in serverfull but omits its declared datastore.schemas unit %s", filepath.ToSlash(path), setupUnit)
			}
		}
	}
	slices.Sort(got)
	t.Logf("verified %d unique datastore.schemas contributions across selected serverfull domain leaves", len(got))
}
