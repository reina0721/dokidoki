package compat_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestServerfullAuthAndRBACSlotsRetireLegacyShims(t *testing.T) {
	c := serverfull.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	// Modern sessionguard slots MUST be hosted by platform.sessionguard with cardinality 1.
	for _, slot := range []string{"sessionguard.session-resolver@1", "sessionguard.permission-check@1"} {
		if graph.Hosts[slot] != "platform.sessionguard" {
			t.Errorf("slot %s host = %q, want platform.sessionguard", slot, graph.Hosts[slot])
		}
	}
	// Retired legacy shims MUST NOT exist anywhere in serverfull.
	for _, retired := range []string{"sessionguard.sessions@1", "sessionguard.paths@1", "validation.rules@1"} {
		if owner, ok := graph.Hosts[retired]; ok {
			t.Errorf("retired legacy slot %s still hosted by %s", retired, owner)
		}
	}
	for _, retiredUnit := range []string{"domains.accounts.subject", "platform.validation.dto"} {
		if slices.Contains(c.Profile.Selected, retiredUnit) {
			t.Errorf("retired legacy unit %s still selected in serverfull", retiredUnit)
		}
	}
	if prov := graph.Providers["domains.secrets.http"]["secrets.read@1"]; prov != "integrations.secretreader.read" {
		t.Fatalf("domains.secrets.http must consume secrets.read@1 from integrations.secretreader.read, got %q", prov)
	}
}

func TestServerfullSecretsRejectsCookieOnlyWithCORSIntactLive(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, 0)
	site := fixtures.Start(t, "dev", db)

	req := httptest.NewRequest(http.MethodGet, site.URL+"/api/v1/admin/secrets/staging", nil)
	req.RequestURI = ""
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("Accept-Language", "zh-CN")
	fixtures.SetSession(req, "cookie-token-not-allowed")

	resp, err := site.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for cookie-only secrets call, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatalf("CORS header stripped on 401: %+v", resp.Header)
	}
	if resp.Header.Get("Content-Language") != "zh-Hans" {
		t.Fatalf("expected zh-Hans error message, got %q", resp.Header.Get("Content-Language"))
	}
	var env transport.ErrorEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil || env.Error.Code != "auth.bearer_required" {
		t.Fatalf("expected auth.bearer_required, got %+v (%v)", env, err)
	}
}
