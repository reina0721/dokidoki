package videoindexworker_test

import (
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/videoindexops"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/videoindexworker"
)

func TestVideoRepairReleaseBoundaries(t *testing.T) {
	cases := []struct {
		catalog  assemble.Catalog
		unit     string
		required map[string]string
	}{
		{videoindexworker.Catalog(), "domains.videos.index-worker", map[string]string{
			"videos.index-claims@1": "domains.videos.adapter.mongo.index-intents", "video-search.projection@1": "integrations.elasticvideo.index",
			"videos.index-inventory@1": "domains.videos.adapter.mongo.index-inventory", "videos.index-restorer@1": "domains.videos.adapter.mongo.index-restorer",
			"time.wait@1": "system.primitives.clock",
		}},
		{videoindexops.Catalog(), "domains.videos.index-ops", map[string]string{
			"videos.index-operator@1": "domains.videos.adapter.mongo.index-intents", "videos.index-inventory@1": "domains.videos.adapter.mongo.index-inventory",
		}},
	}
	full := serverfull.Catalog()
	withoutPreparation := full.Profile
	withoutPreparation.Selected = slices.DeleteFunc(slices.Clone(full.Profile.Selected), func(id string) bool { return id == "domains.videos.index-preparation" })
	if _, err := assemble.Resolve(withoutPreparation, full.Manifests); err == nil {
		t.Fatal("a custom site selected video writes without durable storage preparation")
	}
	for _, tc := range cases {
		graph, err := assemble.Resolve(tc.catalog.Profile, tc.catalog.Manifests)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(full.Profile.Selected, tc.unit) {
			t.Fatal("public server selected offline operation", tc.unit)
		}
		if len(graph.Providers[tc.unit]) != len(tc.required) {
			t.Fatal("unexpected worker capability", tc.unit)
		}
		for need, provider := range tc.required {
			if graph.Providers[tc.unit][need] != provider {
				t.Fatalf("%s: expected %s from %s", tc.unit, need, provider)
			}
		}
		for _, id := range []string{"system.http.accept", "system.mongo.readiness", "domains.videos.management-http", "system.maintenance.run", "domains.videos.adapter.mongo.setup"} {
			if _, ok := graph.Units[id]; ok {
				t.Fatal("unrelated component selected", id)
			}
		}
	}
	if slices.Contains(videoindexops.Catalog().Profile.Selected, "integrations.elasticvideo.index") {
		t.Fatal("operator's database-only command acquired search access")
	}
}
