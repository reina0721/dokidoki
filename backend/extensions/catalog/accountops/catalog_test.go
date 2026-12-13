package accountops_test

import (
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/accountops"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
)

func TestAccountOpsUsesIsolatedHostOnlySelection(t *testing.T) {
	c := accountops.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	const ops = "domains.accounts.ops"
	const store = "domains.accounts.store"
	if graph.Providers[ops]["accounts.credentials@1"] != store || graph.Providers[ops]["audit.recorder@1"] != "platform.audit.recorder" {
		t.Fatalf("unexpected accountops provider wiring: %+v", graph.Providers[ops])
	}
	full := serverfull.Catalog()
	if slices.Contains(full.Profile.Selected, ops) {
		t.Fatal("online public server profile must not include host-only break-glass ops unit")
	}
	for _, forbidden := range []string{"domains.accounts.http", "domains.accounts.security-http", "system.http.accept", "system.http.stream"} {
		if _, ok := graph.Units[forbidden]; ok {
			t.Fatalf("accountops unexpectedly selected online HTTP unit %s", forbidden)
		}
	}
}
