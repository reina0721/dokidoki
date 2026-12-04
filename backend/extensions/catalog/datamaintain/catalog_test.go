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
	if len(g.Units) != 32 {
		t.Fatalf("unexpected maintenance selection %d", len(g.Units))
	}
	const runner = "system.maintenance.repair-runner"
	const checkpoints = "system.maintenance.adapter.mongo.checkpoints"
	for _, edge := range []struct{ consumer, port, provider string }{
		{"domains.assets.inventory", "assets.inventory-facts@1", "domains.assets.adapter.mongo.inventory"},
		{"system.maintenance.run", "maintenance.repair-runner@1", runner},
		{"system.maintenance.run", "time.clock@1", "system.primitives.clock"},
		{runner, "maintenance.checkpoints@1", checkpoints},
		{runner, "transaction.boundary@1", "system.mongo.pool"},
		{checkpoints, "mongo.database@1", "system.mongo.pool"},
		{"domains.accounts.adapter.mongo.repair", "mongo.repair-step@1", "system.maintenance.adapter.mongo.repair-step"},
	} {
		if got := g.Providers[edge.consumer][edge.port]; got != edge.provider {
			t.Errorf("%s requires %s from %s, got %s", edge.consumer, edge.port, edge.provider, got)
		}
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
		if id != "system.config.source" && id != "system.mongo.pool" && id != "system.primitives.clock" && slices.Contains(full.Selected, id) {
			t.Fatal("public server acquired offline maintenance", id)
		}
	}
}
