package archcold_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

func TestWholesaleDomainRemoval(t *testing.T) {
	f := productCheckout(t, "wholesale-domain-removal", true)
	stageArchiveTask(t, f.root, f.dir)
	for _, path := range []string{"extensions/domains", "tests/compat", ".env"} {
		if _, err := os.Stat(filepath.Join(f.dir, path)); !os.IsNotExist(err) {
			t.Fatalf("unexpected checkout input %s: %v", path, err)
		}
	}
	if generated := f.catalogs(); len(generated) != 0 {
		t.Fatalf("checkout already contains generated variants: %v", generated)
	}
	f.catalog("generate", "minimal", 0)
	f.catalog("check", "minimal", 0)
	f.binary("minimal")
	f.observeListeners = true
	f.run("minimal", true, 0)
	f.platformDependencies("minimal", "extensions/domains", "extensions/system/http", "extensions/system/datastore", "extensions/integrations/datastore_mongo", "extensions/catalog/serverfull")
	f.catalog("generate", "serverfull", 0)
	f.checkFullPreflight("full preflight without domains", f.removedSelectedUnits("extensions/domains"),
		`missing selected unit "domains.probes.http"`, `missing selected unit "domains.probes.require-writer"`)
}

func TestWholesaleHTTPRemoval(t *testing.T) {
	f := productCheckout(t, "wholesale-http-removal", false)
	stageArchiveTask(t, f.root, f.dir)
	for _, profile := range []string{"minimal", "serverfull"} {
		b, err := os.ReadFile(filepath.Join(f.dir, "extensions/catalog", profile, "profile.json"))
		if err != nil {
			t.Fatal(err)
		}
		var p spi.Profile
		if err = json.Unmarshal(b, &p); err != nil {
			t.Fatal(err)
		}
		f.data.Selected[profile] = p.Selected
		f.catalog("generate", profile, 0)
		f.catalog("check", profile, 0)
	}
	httpSources := archiveHashes(t, filepath.Join(f.dir, "extensions/system/http"), func(string) bool { return true })
	if len(httpSources) < 2 || httpSources["extension.go"] == "" || !slices.Contains(f.data.Selected["serverfull"], "system.http.accept") {
		t.Fatal("expected native HTTP owner")
	}
	f.data.SourceBefore = f.sources()
	f.data.CatalogBefore = f.catalogs()
	f.remove("extensions/system/http")
	for file := range f.data.CatalogBefore {
		f.remove("extensions/catalog/" + file)
	}
	f.catalog("generate", "minimal", 0)
	f.catalog("check", "minimal", 0)
	f.binary("minimal")
	f.observeListeners = true
	f.run("minimal", true, 0)
	f.platformDependencies("minimal", "extensions/system/http", "extensions/platform/webpolicy", "extensions/system/datastore", "extensions/integrations/datastore_mongo", "extensions/domains")
	f.catalog("generate", "serverfull", 0)
	f.checkFullPreflight("site startup without configuration", f.removedSelectedUnits("extensions/system/http"),
		`missing selected unit "system.http.accept"`, `missing selected unit "system.http.metrics"`,
		"unit domains.probes.http orphan contribution transport.http.routes@1")
	f.platformDependencies("server", "extensions/system/http")
	f.data.SourceAfter = f.sources()
	if len(f.data.SourceBefore)-len(f.data.SourceAfter) != len(httpSources) {
		t.Fatal("wrong number of physically removed files")
	}
	for rel, sum := range f.data.SourceAfter {
		if f.data.SourceBefore[rel] != sum {
			t.Fatal("changed consumer", rel)
		}
	}
}
