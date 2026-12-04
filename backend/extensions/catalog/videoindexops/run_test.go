package videoindexops_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/videoindexops"
	"slices"
	"testing"
)

func TestIndexInspectionUsesOnlyDomainIntentsAndDatabase(t *testing.T) {
	catalog := videoindexops.Catalog()
	graph, err := assemble.Resolve(catalog.Profile, catalog.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"domains.videos.adapter.mongo.index-intents", "domains.videos.adapter.mongo.index-inventory", "domains.videos.index-ops", "system.config.source", "system.mongo.pool"}
	if !slices.Equal(catalog.Profile.Selected, want) || graph.Providers["domains.videos.index-ops"]["videos.index-operator@1"] != "domains.videos.adapter.mongo.index-intents" {
		t.Fatal("operations must work with the authoritative ledger and without an external search client")
	}
}
