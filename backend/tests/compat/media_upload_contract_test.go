package compat_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestMediaUploadSessionRoutesAndAssetCapabilitiesWiredInServerfull(t *testing.T) {
	c := serverfull.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range []struct{ consumer, cap, provider string }{
		{"domains.avatars.http", "assets.avatar@1", "domains.assets.avatars"},
		{"domains.feedgroups.http", "assets.group-cover@1", "domains.assets.covers"},
		{"domains.videos.http", "assets.video-cover@1", "domains.assets.covers"},
		{"domains.videos.http", "assets.video-stream@2", "domains.assets.streams"},
	} {
		if got := graph.Providers[pair.consumer][pair.cap]; got != pair.provider {
			t.Errorf("%s requires %s from %s, got %q", pair.consumer, pair.cap, pair.provider, got)
		}
	}

	routes := map[string]bool{}
	for _, m := range c.Manifests {
		for _, u := range m.Units {
			if !slices.Contains(c.Profile.Selected, u.ID) {
				continue
			}
			for _, contrib := range u.Contributes {
				if contrib.Slot == "transport.http.routes" {
					for _, id := range contrib.IDs {
						routes[id] = true
					}
				}
			}
		}
	}
	for _, want := range []string{
		"POST /api/v1/avatars/upload-sessions",
		"POST /api/v1/feed-groups/cover-upload-sessions",
		"POST /api/v1/videos/cover-upload-sessions",
		"POST /api/v1/videos/upload-sessions",
	} {
		if !routes[want] {
			t.Errorf("serverfull missing modern upload session route %q", want)
		}
	}
}

func TestServerfullUnauthenticatedUploadSessionsReturn401EnvelopeLive(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, 0)
	site := fixtures.Start(t, "dev", db)

	for _, path := range []string{
		"/api/v1/avatars/upload-sessions",
		"/api/v1/videos/cover-upload-sessions",
		"/api/v1/videos/upload-sessions",
	} {
		req := httptest.NewRequest(http.MethodPost, site.URL+path, strings.NewReader(`{}`))
		req.RequestURI = ""
		resp, err := site.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var env transport.ErrorEnvelope
		err = json.NewDecoder(resp.Body).Decode(&env)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized || err != nil || env.Error.Code != "auth.unauthenticated" {
			t.Fatalf("POST %s without auth: status=%d env=%+v err=%v", path, resp.StatusCode, env, err)
		}
	}
}
