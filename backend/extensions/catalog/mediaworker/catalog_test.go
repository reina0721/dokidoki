package mediaworker_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/mediaworker"
)

func TestMediaWorkerSelectionIsolatesHeavyMediaPipelineFromHTTP(t *testing.T) {
	c := mediaworker.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	if got := graph.Hosts["jobs.handlers@1"]; got != "system.jobs.media-worker" {
		t.Fatalf("jobs.handlers@1 receiver = %q, want system.jobs.media-worker", got)
	}
	for _, forbidden := range []string{"system.http.accept", "system.jobs.general-worker"} {
		if _, exists := graph.Units[forbidden]; exists {
			t.Fatalf("mediaworker profile must not select %s", forbidden)
		}
	}
	for _, required := range []string{
		"integrations.mediaproc.processor",
		"integrations.objectstorage.store",
		"integrations.speechasr.transcriber",
		"domains.assets.image-worker",
		"domains.transcode.worker",
		"domains.subtitles.worker",
	} {
		if _, exists := graph.Units[required]; !exists {
			t.Fatalf("mediaworker profile missing required unit %s", required)
		}
	}
	for id := range graph.Units {
		if strings.HasPrefix(id, "integrations.") && !strings.HasPrefix(id, "integrations.datastore-") {
			if got := graph.Providers[id]["dependency.gates@1"]; got != "system.dependency.channels" {
				t.Errorf("integration %s must bind dependency.gates@1 to system.dependency.channels, got %q", id, got)
			}
		}
	}
	if !slices.Contains(c.Profile.Selected, "system.jobs.media-worker") {
		t.Fatal("mediaworker profile.json must explicitly select system.jobs.media-worker")
	}
}
