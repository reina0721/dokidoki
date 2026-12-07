package favorites

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type setups struct {
	got docconn.Preparation
	err error
}

func (s *setups) AddSetup(v docconn.Preparation) error { s.got = v; return s.err }

type assetSourceSink struct {
	sources []media.Source
	err     error
}

func (a *assetSourceSink) AddSource(src media.Source) error {
	a.sources = append(a.sources, src)
	return a.err
}

func TestSetupContribution(t *testing.T) {
	rejection := errors.New("duplicate owner")
	s := &setups{err: rejection}
	if err := RegisterSetups(SetupInputs{Setups: s}); !errors.Is(err, rejection) {
		t.Fatal(err)
	}
	if s.got.ID != "favorites" || s.got.Order != 100 || s.got.Suborder != 0 || s.got.Ensure == nil {
		t.Fatalf("unexpected preparation %+v", s.got)
	}
}

func TestAssetUsesContribution(t *testing.T) {
	sink := &assetSourceSink{}
	if err := RegisterAssets(AssetInputs{Out: sink}); err != nil {
		t.Fatalf("RegisterAssets: %v", err)
	}
	if len(sink.sources) != 1 || sink.sources[0].ID != "favorites" || sink.sources[0].Reader == nil {
		t.Fatalf("unexpected asset source: %+v", sink.sources)
	}
}

func TestFavoritesManifestOpenAPIAndLocalesParity(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil || len(keys) == 0 {
		t.Fatalf("locales.Catalog().Validate(): keys=%v err=%v", keys, err)
	}
	for _, loc := range []string{"en", "zh-Hans", "zh-Hant", "ja", "ko"} {
		gotLoc, msg := locales.Catalog().Render([]string{loc}, "favorites.folder_full", nil)
		if gotLoc != loc || msg == "" || msg == "favorites.folder_full" {
			t.Fatalf("locale %s failed to render: gotLoc=%q msg=%q", loc, gotLoc, msg)
		}
	}

	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if manifest.Format != spi.NamedFormat || manifest.ID != "domains.favorites" {
		t.Fatalf("unexpected manifest header: %+v", manifest)
	}
	declared := map[string]bool{}
	hasAssetsUnit := false
	for _, u := range manifest.Units {
		if err := u.ValidateBindings(manifest.Format); err != nil {
			t.Fatalf("unit %s ValidateBindings: %v", u.ID, err)
		}
		if u.ID == "domains.favorites.assets" {
			hasAssetsUnit = true
		}
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				for _, id := range c.IDs {
					declared[id] = true
				}
			}
		}
	}
	if !hasAssetsUnit {
		t.Fatal("missing domains.favorites.assets unit in extension.json")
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
