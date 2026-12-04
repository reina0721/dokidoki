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
		"CORS_ALLOWED_ORIGINS": "https://web.example", "DATABASE_NAME": name, "DATABASE_URI": uri,
		"DATABASE_MAX_POOL_SIZE": "10", "DATABASE_TIMEOUT": "8s",
		"GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_CREATE_ATTEMPTS":   "3",
		"GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS": "5",
		"GENERAL_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS":         "60",
		"GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS":        "1800000",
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

func TestModernProductInventoryBeforeStartup(t *testing.T) {
	load := fixtureConfig("mongodb://127.0.0.1:1/", "unopened")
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
		"domains.secrets.http",
		"domains.probes.http",
		"platform.webpolicy.json",
		"platform.sessionguard",
		"system.database.pool",
		"system.http.accept",
	} {
		if !slices.Contains(catalog.Profile.Selected, unit) {
			t.Fatalf("product assembly omits modern contract owner %s", unit)
		}
	}

	// Verify every registered route in serverfull uses either /healthz, /readyz, or /api/v1/*.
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
					if !ok || (p != "/healthz" && p != "/readyz" && !strings.HasPrefix(p, "/api/v1/")) {
						t.Errorf("route %q from %s violates modern /api/v1 prefix rule", routeID, u.ID)
					}
				}
			}
		}
	}
	if len(seen) < 60 {
		t.Fatalf("unexpectedly small modern route inventory: %d", len(seen))
	}
}
