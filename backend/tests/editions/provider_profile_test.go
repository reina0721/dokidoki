package editions_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

type editionSelection = spi.Profile

func editProductProvider(t *testing.T, dir, old, new string) editionSelection {
	t.Helper()
	path := filepath.Join(dir, "extensions", "catalog", "serverfull", "profile.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var plan editionSelection
	if err = json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Format != 1 || plan.ID != "serverfull" || old == "" && new == "" {
		t.Fatal("invalid product swap", old, new)
	}
	if old != "" {
		i := slices.Index(plan.Selected, old)
		if i < 0 {
			t.Fatal("provider missing from original full edition", old)
		}
		plan.Selected = slices.Delete(plan.Selected, i, i+1)
	}
	if new != "" {
		if slices.Contains(plan.Selected, new) {
			t.Fatal("duplicate replacement", new)
		}
		plan.Selected = append(plan.Selected, new)
	}
	slices.Sort(plan.Selected)
	raw, err = json.MarshalIndent(plan, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, append(raw, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	return plan
}
func replaceProductProvider(t *testing.T, dir, old, new string) {
	t.Helper()
	editProductProvider(t, dir, old, new)
}
