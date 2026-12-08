package serverlite_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverlite"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func TestServerLiteResolvesAllBusinessDomainsWithoutMongoDriver(t *testing.T) {
	c := serverlite.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatalf("serverlite resolve failed: %v", err)
	}
	for id := range graph.Units {
		if strings.Contains(id, "mongo") {
			t.Fatalf("serverlite must not select any MongoDB unit, found %q", id)
		}
	}
	for _, mustHave := range []string{
		"system.storage.router",
		"system.storage.sync",
		"system.storage.manager",
		"system.controlconfig.store",
		"system.datastore.coordinator",
		"system.eventbus.relay",
		"integrations.datastore-sqlite.driver",
		"integrations.datastore-postgres.driver",
		"domains.accounts.http",
		"domains.videos.http",
		"domains.monetization.http",
		"domains.runtimeconfig.http",
	} {
		if !slices.Contains(c.Profile.Selected, mustHave) {
			t.Errorf("serverlite missing expected unit %q", mustHave)
		}
	}
}

func TestServerLiteZeroConfigBootOnIsolatedSQLite(t *testing.T) {
	dataDir := t.TempDir()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	_ = ln.Close()
	load := func(_ context.Context, keys []string) (map[string]string, error) {
		out := map[string]string{}
		for _, k := range keys {
			switch k {
			case "DATA_DIR":
				out[k] = dataDir
			case "SERVER_HOST":
				out[k] = "127.0.0.1"
			case "SERVER_PORT":
				out[k] = port
			}
		}
		return out, nil
	}
	plan, err := assemble.Build(t.Context(), serverlite.Catalog(), load)
	if err != nil {
		t.Fatalf("zero-config serverlite assemble.Build failed: %v", err)
	}
	app, err := host.New(plan, host.Options{})
	if err != nil {
		t.Fatalf("host.New failed: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("zero-config serverlite Start failed: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Stop(context.Background())
	})

	// Verify physically isolated SQLite databases + local master.key + blobs dir were created automatically!
	for _, rel := range []string{"control.db", "data.db", "jobs.db", "audit.db", "master.key"} {
		p := filepath.Join(dataDir, rel)
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected zero-config artifact %s to be auto-created: %v", rel, err)
		}
	}
}
