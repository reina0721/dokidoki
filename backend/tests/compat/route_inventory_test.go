package compat_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
)

func fixtureConfig(uri, name string) assemble.LoadConfig {
	values := map[string]string{
		"SERVER_ENV": "stg", "SERVER_HOST": "127.0.0.1", "SERVER_TLS_MODE": "proxy",
		"CORS_ALLOWED_ORIGINS":                                      "https://web.example",
		"GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_CREATE_ATTEMPTS":   "3",
		"GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS": "5",
		"GENERAL_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS":         "60",
		"GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS":        "1800000",
	}
	if uri != "" {
		values["DATABASE_URI"] = uri
		values["DATABASE_NAME"] = name
		values["DATABASE_MAX_POOL_SIZE"] = "10"
		values["DATABASE_TIMEOUT"] = "8s"
	}
	return func(_ context.Context, keys []string) (map[string]string, error) {
		out := make(map[string]string, len(keys))
		for _, k := range keys {
			if v, ok := values[k]; ok {
				out[k] = v
			}
		}
		return out, nil
	}
}

func isAllowedProductRoutePath(p string) bool {
	if p == "/healthz" || p == "/readyz" {
		return true
	}
	for _, prefix := range []string{"/api/v1/", "/.well-known/", "/xrpc/", "/@{", "/hosted-ui/"} {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

func TestModernProductInventoryBeforeStartup(t *testing.T) {
	dataDir := t.TempDir()
	baseLoad := fixtureConfig("", "")
	load := func(ctx context.Context, keys []string) (map[string]string, error) {
		out, err := baseLoad(ctx, keys)
		if err != nil {
			return nil, err
		}
		for _, k := range keys {
			if k == "DATA_DIR" {
				out[k] = dataDir
			}
		}
		return out, nil
	}
	catalog := serverfull.Catalog()
	if _, err := assemble.Build(t.Context(), catalog, load); err != nil {
		t.Fatal("complete modern inventory failed to assemble:", err)
	}
	for _, unit := range []string{
		"domains.accounts.http",
		"domains.avatars.http",
		"domains.invitations.http",
		"domains.profiles.http",
		"domains.rbac.http",
		"domains.verification.http",
		"domains.assets.setup",
		"domains.favorites.http",
		"domains.history.http",
		"domains.blocking.http",
		"domains.relationships.http",
		"domains.feedgroups.http",
		"domains.feed.http",
		"domains.tags.http",
		"domains.videos.http",
		"domains.votes.http",
		"domains.comments.http",
		"domains.danmaku.http",
		"domains.danmaku.setup",
		"domains.runtimeconfig.http",
		"domains.secrets.http",
		"domains.probes.http",
		"platform.webpolicy.json",
		"platform.sessionguard",
		"system.controlconfig.store",
		"system.storage.router",
		"system.storage.manager",
		"system.datastore.coordinator",
		"system.http.accept",
	} {
		if !slices.Contains(catalog.Profile.Selected, unit) {
			t.Fatalf("product assembly omits modern contract owner %s", unit)
		}
	}

	// Verify every registered route in serverfull uses a recognized modern API, probe, or protocol prefix.
	seen := map[string]string{}
	for _, m := range catalog.Manifests {
		for _, u := range m.Units {
			if !slices.Contains(catalog.Profile.Selected, u.ID) {
				continue
			}
			for _, c := range u.Contributes {
				if c.Slot != "transport.http.routes" {
					continue
				}
				for _, routeID := range c.IDs {
					if prev, dup := seen[routeID]; dup {
						t.Errorf("duplicate route %q declared by both %s and %s", routeID, prev, u.ID)
					}
					seen[routeID] = u.ID
					_, p, ok := strings.Cut(routeID, " ")
					if !ok || !isAllowedProductRoutePath(p) {
						t.Errorf("route %q from %s violates modern route prefix rule", routeID, u.ID)
					}
				}
			}
		}
	}
	if len(seen) < 60 {
		t.Fatalf("unexpectedly small modern route inventory: %d", len(seen))
	}
}
