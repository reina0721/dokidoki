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
	want := []string{
		"domains.videos.index-intents",
		"domains.videos.index-inventory",
		"domains.videos.index-ops",
		"integrations.datastore-mongo.driver",
		"integrations.datastore-postgres.driver",
		"integrations.datastore-sqlite.driver",
		"system.config.source",
		"system.datastore.coordinator",
		"system.storage.readiness",
		"system.storage.router",
	}
	if !slices.Equal(catalog.Profile.Selected, want) || graph.Providers["domains.videos.index-ops"]["videos.index-operator@1"] != "domains.videos.index-intents" {
		t.Fatal("operations must work with the authoritative ledger and without an external search client")
	}
}
