package bookmarks

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/internal/locales"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type setupSink struct {
	got datastore.SchemaSpec
	err error
}

func (s *setupSink) AddSchema(v datastore.SchemaSpec) error { s.got = v; return s.err }

type exportSink struct{ sources []content.ExportSource }

func (e *exportSink) AddExportSource(s content.ExportSource) error {
	e.sources = append(e.sources, s)
	return nil
}

type cleanupSink struct{ hooks []content.CleanupHook }

func (c *cleanupSink) AddCleanupHook(h content.CleanupHook) error {
	c.hooks = append(c.hooks, h)
	return nil
}

type schemaSink struct{ specs []runtimecfg.SchemaSpec }

func (s *schemaSink) AddSchema(spec runtimecfg.SchemaSpec) error {
	s.specs = append(s.specs, spec)
	return nil
}

func TestSetupExportCleanupAndRuntimeCfgSchemaContributions(t *testing.T) {
	rejection := errors.New("duplicate owner")
	s := &setupSink{err: rejection}
	if err := RegisterSetups(SetupInputs{Schemas: s}); !errors.Is(err, rejection) {
		t.Fatal(err)
	}
	if s.got.ID != "bookmarks" || len(s.got.Collections) != 1 {
		t.Fatalf("unexpected setup schema: %+v", s.got)
	}

	exp := &exportSink{}
	if err := RegisterExport(ExportInputs{Out: exp}); err != nil {
		t.Fatal(err)
	}
	if len(exp.sources) != 1 || exp.sources[0].ID != "bookmarks" || exp.sources[0].Filename != "bookmarks-export.json" {
		t.Fatalf("unexpected export source: %+v", exp.sources)
	}

	cln := &cleanupSink{}
	if err := RegisterCleanup(CleanupInputs{Hooks: cln}); err != nil {
		t.Fatal(err)
	}
	if len(cln.hooks) != 1 || cln.hooks[0].ID != "bookmarks" || cln.hooks[0].AnonymizeAccount == nil {
		t.Fatalf("unexpected cleanup hook: %+v", cln.hooks)
	}

	sch := &schemaSink{}
	if err := RegisterRuntimeCfgSchema(SchemaInputs{Schemas: sch}); err != nil {
		t.Fatal(err)
	}
	if len(sch.specs) != 1 || sch.specs[0].Namespace != "library" || len(sch.specs[0].Fields) != 5 {
		t.Fatalf("unexpected library runtimecfg schema: %+v", sch.specs)
	}
	keys := map[string]bool{}
	for _, f := range sch.specs[0].Fields {
		keys[f.Key] = true
	}
	for _, required := range []string{"watchLaterMaxItems", "autoRemovePercent", "autoRemoveFromWatchLater", "favoriteMaxItems", "bookmarksMaxExport"} {
		if !keys[required] {
			t.Errorf("library runtimecfg schema missing field %q", required)
		}
	}
}

func TestBookmarksManifestOpenAPIAndLocalesParity(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil || len(keys) == 0 {
		t.Fatalf("locales.Catalog().Validate(): keys=%v err=%v", keys, err)
	}
	for _, loc := range []string{"en", "zh-Hans", "zh-Hant", "ja", "ko"} {
		gotLoc, msg := locales.Catalog().Render([]string{loc}, "bookmarks.too_many_tags", nil)
		if gotLoc != loc || msg == "" || msg == "bookmarks.too_many_tags" {
			t.Fatalf("locale %s failed to render: gotLoc=%q msg=%q", loc, gotLoc, msg)
		}
	}

	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if manifest.Format != spi.NamedFormat || manifest.ID != "domains.bookmarks" {
		t.Fatalf("unexpected manifest header: %+v", manifest)
	}
	declared := map[string]bool{}
	for _, u := range manifest.Units {
		if err := u.ValidateBindings(manifest.Format); err != nil {
			t.Fatalf("unit %s ValidateBindings: %v", u.ID, err)
		}
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				for _, id := range c.IDs {
					declared[id] = true
				}
			}
		}
	}

	rawOpenAPI, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawOpenAPI, &doc); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	documented := map[string]bool{}
	for p, methods := range doc.Paths {
		for m := range methods {
			documented[strings.ToUpper(m)+" "+p] = true
		}
	}
	if len(declared) != len(documented) {
		t.Fatalf("route count mismatch: declared=%d documented=%d", len(declared), len(documented))
	}
	for id := range declared {
		if !documented[id] {
			t.Errorf("declared route %q missing from openapi.yaml", id)
		}
	}
}
