package arch_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

// Catch stale controls before paying for the cold compilation of every domain.
// Use the same owner list and selections as the physical tests.
func TestPhysicalRemovalSelectionControls(t *testing.T) {
	root := projectRoot(t)
	var manifests []spi.Manifest
	for _, pattern := range registrationManifests {
		files, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			var m manifestfile.ExtensionFile
			if err = manifestfile.Read(f, &m); err != nil {
				t.Fatal(err)
			}
			manifests = append(manifests, m.Manifest)
		}
	}
	check := func(cut string, selected []string) {
		t.Helper()
		available := slices.DeleteFunc(slices.Clone(manifests), func(m spi.Manifest) bool { return cut != "" && (m.ID == cut || strings.HasPrefix(m.ID, cut+".")) })
		if _, err := assemble.Resolve(spi.Profile{ID: "cut", Format: spi.Format, Selected: selected}, available); err != nil {
			t.Fatalf("after removing %s: %v", cut, err)
		}
	}
	var full spi.Profile
	if err := manifestfile.Read(filepath.Join(root, "extensions/catalog/serverfull/profile.json"), &full); err != nil {
		t.Fatal(err)
	}
	thin, without := favoritesRemovalSelections(full.Selected)
	check("", thin)
	check("domains.favorites", without)
	owners := domainRemovalManifests(t, root)
	if len(owners) != len(domainCopyMarkers) {
		t.Fatalf("physical owners=%d markers=%d", len(owners), len(domainCopyMarkers))
	}
	for _, file := range owners {
		name := filepath.Base(filepath.Dir(file))
		if domainCopyMarkers[name] == "" {
			t.Fatal("unwitnessed physical owner", name)
		}
		survivor := "domains.greeting.http"
		if name == "greeting" {
			survivor = "domains.probes.http"
		}
		check("domains."+name, copyRemovalSelection(survivor))
	}
}
