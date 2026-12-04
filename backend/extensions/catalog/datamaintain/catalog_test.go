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
	if len(g.Units) != 27 {
		t.Fatalf("unexpected maintenance selection %d", len(g.Units))
	}
	run := "system.mongomaintenance.run"
	if g.Providers[run]["maintenance.repair-runner@1"] != "system.mongomaintenance.repair-step" || g.Providers["system.mongomaintenance.repair-step"]["transaction.within@1"] != "system.mongo.pool" {
		t.Fatal("maintenance command did not select its own pool")
	}
	var indexes, repairs, reports []string
	for id, u := range g.Units {
		if strings.HasSuffix(id, ".setup") || strings.HasPrefix(id, "integrations.") || strings.HasPrefix(id, "system.http.") {
			t.Fatal("interactive or network delivery component in maintenance profile", id)
		}
		for _, entry := range u.Contributes {
			switch entry.Slot {
			case "maintenance.inspect":
				indexes = append(indexes, entry.IDs...)
			case "maintenance.repair":
				repairs = append(repairs, entry.IDs...)
			case "maintenance.retention":
				reports = append(reports, entry.IDs...)
			default:
				t.Fatal("unexpected side effect contribution", entry.Slot)
			}
		}
	}
	slices.Sort(indexes)
	slices.Sort(repairs)
	slices.Sort(reports)
	if len(indexes) != 12 || len(slices.Compact(indexes)) != 12 || !slices.Equal(repairs, []string{"accounts.uid", "comments.floor", "videos.id"}) || !slices.Equal(reports, []string{"accounts", "assets", "comments", "verification", "videos"}) {
		t.Fatal("maintenance coverage changed")
	}
	full := serverfull.Catalog().Profile
	for _, id := range c.Profile.Selected {
		if id != "system.config.source" && id != "system.mongo.pool" && slices.Contains(full.Selected, id) {
			t.Fatal("public server acquired offline maintenance", id)
		}
	}
}
