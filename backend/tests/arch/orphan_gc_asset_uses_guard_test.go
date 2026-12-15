package arch_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

func orphanGCAssetUsesViolations(assetUnits []string, profiles map[string][]string) []string {
	var issues []string
	requiredProfiles := []string{"serverfull", "asyncworker", "ops"}
	for _, profileID := range requiredProfiles {
		selected, ok := profiles[profileID]
		if !ok {
			issues = append(issues, fmt.Sprintf("missing required profile %q", profileID))
			continue
		}
		for _, unitID := range assetUnits {
			if !slices.Contains(selected, unitID) {
				issues = append(issues, fmt.Sprintf("profile %q omits assets.uses@1 contributor %q (orphan GC or asset inventory would miss live files)", profileID, unitID))
			}
		}
	}
	slices.Sort(issues)
	return issues
}

// TestOrphanGCAndInventoryCoverAllAssetUsesContributors enforces that every domain
// unit contributing to passive slot assets.uses@1 is selected in both asyncworker
// (domains.assets.orphan-gc) and datamaintain (domains.assets.inventory), so
// orphan garbage collection can never mistakenly purge live domain files.
func TestOrphanGCAndInventoryCoverAllAssetUsesContributors(t *testing.T) {
	// Negative control: verify omitting an assets.uses@1 contributor is caught.
	neg := orphanGCAssetUsesViolations(
		[]string{"domains.visualworks.assets", "domains.cocreate.assets"},
		map[string][]string{
			"serverfull":  {"domains.visualworks.assets", "domains.cocreate.assets"},
			"asyncworker": {"domains.visualworks.assets"},
			"ops":         {"domains.visualworks.assets", "domains.cocreate.assets"},
		},
	)
	if len(neg) != 1 || !strings.Contains(neg[0], "domains.cocreate.assets") {
		t.Fatalf("negative control failed: expected missing domains.cocreate.assets in asyncworker, got %v", neg)
	}

	root := projectRoot(t)
	matches, err := filepath.Glob(filepath.Join(root, "extensions", "domains", "*", "*", "extension.json"))
	if err != nil {
		t.Fatalf("glob domain manifests: %v", err)
	}
	var assetUnits []string
	for _, mPath := range matches {
		var ext manifestfile.ExtensionFile
		if err := manifestfile.Read(mPath, &ext); err != nil {
			t.Fatalf("read %s: %v", mPath, err)
		}
		if ext.Build != "" {
			continue
		}
		for _, u := range ext.Manifest.Units {
			for _, c := range u.Contributes {
				if c.Slot == "assets.uses" {
					assetUnits = append(assetUnits, u.ID)
				}
			}
		}
	}
	slices.Sort(assetUnits)
	assetUnits = slices.Compact(assetUnits)
	if len(assetUnits) == 0 {
		t.Fatal("expected at least one assets.uses contributor unit")
	}

	profiles := map[string][]string{}
	for _, profileID := range []string{"serverfull", "asyncworker", "ops"} {
		var p spi.Profile
		pPath := filepath.Join(root, "extensions", "catalog", profileID, "profile.json")
		if err := manifestfile.Read(pPath, &p); err != nil {
			t.Fatalf("read %s: %v", pPath, err)
		}
		profiles[profileID] = p.Selected
	}

	for _, issue := range orphanGCAssetUsesViolations(assetUnits, profiles) {
		t.Error(issue)
	}
}
