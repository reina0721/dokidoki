package ops_test

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/ops"
)

func TestOpsCatalogResolvesWithoutOnlineHTTPOrSMTP(t *testing.T) {
	c := ops.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatalf("resolve ops catalog: %v", err)
	}
	for _, must := range []string{
		"domains.accounts.ops",
		"domains.pats.store",
		"system.maintenance.run",
		"domains.favorites.repair",
		"domains.verification.delivery-ops",
		"domains.videos.index-ops",
		"system.controlconfig.store",
		"system.storage.hydrate",
	} {
		if !slices.Contains(c.Profile.Selected, must) {
			t.Fatalf("ops profile missing expected unit %s", must)
		}
	}
	if graph.Providers["domains.accounts.ops"]["pats.store@1"] != "domains.pats.store" {
		t.Fatalf("expected domains.accounts.ops wired to domains.pats.store, got %+v", graph.Providers["domains.accounts.ops"])
	}
	for _, id := range c.Profile.Selected {
		if strings.HasSuffix(id, ".http") || strings.HasPrefix(id, "system.http.") || strings.HasPrefix(id, "integrations.maildelivery.") {
			t.Fatalf("ops profile unexpectedly selected online HTTP or SMTP unit %s", id)
		}
	}
}

func TestOpsCLIHelpAndNoArgsDoNotTouchStorage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := ops.RunCLI(context.Background(), []string{"--help"}, nil, &stdout, &stderr); err != nil {
		t.Fatalf("expected --help to exit nil without storage, got %v", err)
	}
	for _, sub := range []string{"account", "maintenance", "mail-delivery", "search-index"} {
		if !strings.Contains(stdout.String(), sub) {
			t.Fatalf("root --help missing subcommand %q: %s", sub, stdout.String())
		}
		var subOut, subErr bytes.Buffer
		if err := ops.RunCLI(context.Background(), []string{sub, "--help"}, nil, &subOut, &subErr); err != nil {
			t.Fatalf("%s --help failed: %v", sub, err)
		}
		if subOut.Len() == 0 {
			t.Fatalf("%s --help produced empty usage", sub)
		}
	}

	stdout.Reset()
	stderr.Reset()
	if err := ops.RunCLI(context.Background(), nil, nil, &stdout, &stderr); err == nil {
		t.Fatal("expected invoking dokidoki-ops with zero args to require explicit subcommand")
	}
}
