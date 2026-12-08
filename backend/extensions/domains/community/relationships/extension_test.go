package relationships

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/locales"
	"go.yaml.in/yaml/v3"
)

type captureSchemas struct {
	specs []runtimecfg.SchemaSpec
}

func (c *captureSchemas) AddSchema(spec runtimecfg.SchemaSpec) error {
	c.specs = append(c.specs, spec)
	return nil
}

func TestBindReadStoreAndSchemaWiring(t *testing.T) {
	cfg, err := LoadStoreSettings(t.Context(), config.Values{})
	if err != nil || cfg.MaxFollowing <= 0 {
		t.Fatalf("LoadStoreSettings zero-config: cfg=%+v err=%v", cfg, err)
	}

	readOut, err := BindRead(nil)
	if err != nil {
		t.Fatalf("BindRead: %v", err)
	}
	if readOut.Following == nil || readOut.FeedAuthors == nil || readOut.Mutual == nil || readOut.SpecialFollowers == nil || readOut.Aliases == nil {
		t.Fatalf("BindRead returned nil port: %+v", readOut)
	}

	storeOut, err := BindStore(StoreInputs{Settings: StoreSettings{MaxFollowing: 500}})
	if err != nil {
		t.Fatalf("BindStore: %v", err)
	}
	if storeOut.Store == nil || storeOut.BatchFollow == nil {
		t.Fatalf("BindStore returned nil output: %+v", storeOut)
	}

	sink := &captureSchemas{}
	if err := RegisterSchema(SchemaInputs{Schemas: sink}); err != nil {
		t.Fatalf("RegisterSchema: %v", err)
	}
	if len(sink.specs) != 1 || sink.specs[0].Namespace != "relationships" || len(sink.specs[0].Fields) != 5 {
		t.Fatalf("unexpected registered schema: %+v", sink.specs)
	}
}

func TestLocalesCatalogAllFiveLanguagesParity(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil {
		t.Fatalf("locales catalog validation failed: %v", err)
	}
	if len(keys) < 15 {
		t.Fatalf("expected at least 15 locale keys, got %d", len(keys))
	}
	for _, tag := range []string{"en", "zh-Hans", "zh-Hant", "ja", "ko"} {
		loc, msg := locales.Catalog().Render([]string{tag}, "relationships.invalid_alias", nil)
		if loc != tag || msg == "" || msg == "relationships.invalid_alias" {
			t.Errorf("locale %s failed to render relationships.invalid_alias: loc=%q msg=%q", tag, loc, msg)
		}
	}
}

func TestOpenAPIParityWithManifestRoutes(t *testing.T) {
	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var manifest struct {
		Units []struct {
			ID          string
			Contributes []struct {
				Slot string
				IDs  []string
			}
		}
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("parse extension.json: %v", err)
	}
	var declared []string
	for _, u := range manifest.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				declared = append(declared, c.IDs...)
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
	var documented []string
	for p, methods := range doc.Paths {
		for m := range methods {
			documented = append(documented, strings.ToUpper(m)+" "+p)
		}
	}
	slices.Sort(declared)
	slices.Sort(documented)
	if !slices.Equal(declared, documented) {
		t.Fatalf("route parity mismatch:\n  manifest: %v\n  openapi:  %v", declared, documented)
	}
}
