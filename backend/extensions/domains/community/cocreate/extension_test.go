package cocreate_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate"
	"go.yaml.in/yaml/v3"
)

type captureSetups struct{ items []datastore.SchemaSpec }

func (c *captureSetups) AddSchema(s datastore.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureSchemas struct{ items []runtimecfg.SchemaSpec }

func (c *captureSchemas) AddSchema(s runtimecfg.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureRoutes struct{ ids []string }

func (c *captureRoutes) AddRoute(r transport.Route) error { c.ids = append(c.ids, r.ID); return nil }

type captureHandlers struct{ items []jobs.HandlerSpec }

func (c *captureHandlers) AddHandler(h jobs.HandlerSpec) error {
	c.items = append(c.items, h)
	return nil
}

type captureTargets struct{ ids []string }

func (c *captureTargets) AddTargetResolver(r content.TargetResolver) error {
	c.ids = append(c.ids, r.TargetType)
	return nil
}

type captureEmbeds struct{ ids []string }

func (c *captureEmbeds) AddEmbedResolver(r content.EmbedResolver) error {
	c.ids = append(c.ids, r.Kind)
	return nil
}

type captureSearch struct{ ids []string }

func (c *captureSearch) AddSearchSource(s content.SearchSource) error {
	c.ids = append(c.ids, s.Kind)
	return nil
}

type captureAssets struct{ ids []string }

func (c *captureAssets) AddSource(s media.Source) error {
	c.ids = append(c.ids, s.ID)
	return nil
}

type captureExports struct{ items []content.ExportSource }

func (c *captureExports) AddExportSource(s content.ExportSource) error {
	c.items = append(c.items, s)
	return nil
}

type captureCleanup struct{ items []content.CleanupHook }

func (c *captureCleanup) AddCleanupHook(h content.CleanupHook) error {
	c.items = append(c.items, h)
	return nil
}

type captureInspections struct{ items []port.Inspection }

func (c *captureInspections) AddInspection(i port.Inspection) error {
	c.items = append(c.items, i)
	return nil
}

type noopGuard struct{}

func (noopGuard) Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}
func (noopGuard) RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}
func (noopGuard) RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}
func (noopGuard) RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}

func TestCocreateExtensionRegistrationAndManifestParity(t *testing.T) {
	setups := &captureSetups{}
	if err := cocreate.RegisterSetup(cocreate.SetupInputs{Schemas: setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "cocreate" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}

	schemas := &captureSchemas{}
	if err := cocreate.RegisterSchema(cocreate.SchemaInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "cocreate" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}
	if len(schemas.items[0].Fields) != 9 {
		t.Fatalf("expected 9 runtimecfg fields, got %d", len(schemas.items[0].Fields))
	}

	stOut, err := cocreate.BindStore(cocreate.StoreInputs{})
	if err != nil || stOut.Store == nil {
		t.Fatalf("BindStore: %+v err=%v", stOut, err)
	}

	routes := &captureRoutes{}
	if err := cocreate.RegisterHTTP(cocreate.RouteInputs{
		Routes: routes,
		Store:  stOut.Store,
		Guard:  noopGuard{},
	}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	handlers := &captureHandlers{}
	if err := cocreate.RegisterExportWorker(cocreate.ExportWorkerInputs{
		Store:    stOut.Store,
		Handlers: handlers,
	}); err != nil || len(handlers.items) != 1 || handlers.items[0].ID != "cocreate.export-form-csv" || handlers.items[0].Queue != jobs.QueueHeavy {
		t.Fatalf("RegisterExportWorker: %+v err=%v", handlers.items, err)
	}

	targets := &captureTargets{}
	embeds := &captureEmbeds{}
	sources := &captureSearch{}
	if err := cocreate.RegisterContributions(cocreate.ContributionInputs{
		Store:   stOut.Store,
		Targets: targets,
		Embeds:  embeds,
		Sources: sources,
	}); err != nil {
		t.Fatalf("RegisterContributions: %v", err)
	}
	wantKinds := []string{"poll", "debate", "form"}
	if !slices.Equal(targets.ids, wantKinds) || !slices.Equal(embeds.ids, wantKinds) || !slices.Equal(sources.ids, wantKinds) {
		t.Fatalf("contributions mismatch: targets=%v embeds=%v sources=%v", targets.ids, embeds.ids, sources.ids)
	}

	assets := &captureAssets{}
	if err := cocreate.RegisterAssets(cocreate.AssetInputs{Out: assets}); err != nil || !slices.Equal(assets.ids, []string{"cocreate"}) {
		t.Fatalf("RegisterAssets: %+v err=%v", assets.ids, err)
	}

	exports := &captureExports{}
	if err := cocreate.RegisterExport(cocreate.ExportInputs{Store: stOut.Store, Sources: exports}); err != nil || len(exports.items) != 1 || exports.items[0].ID != "cocreate" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.items, err)
	}

	cleanups := &captureCleanup{}
	if err := cocreate.RegisterCleanup(cocreate.CleanupInputs{Store: stOut.Store, Hooks: cleanups}); err != nil || len(cleanups.items) != 1 || cleanups.items[0].ID != "cocreate" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.items, err)
	}

	inspections := &captureInspections{}
	if err := cocreate.RegisterIndexInspections(cocreate.InspectionInputs{Out: inspections}); err != nil || len(inspections.items) != 1 || inspections.items[0].ID != "cocreate" {
		t.Fatalf("RegisterIndexInspections: %+v err=%v", inspections.items, err)
	}

	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var manifest struct {
		ID    string `json:"id"`
		Units []struct {
			ID          string `json:"id"`
			Contributes []struct {
				Slot string   `json:"slot"`
				IDs  []string `json:"ids"`
			} `json:"contributes"`
		} `json:"units"`
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("parse extension.json: %v", err)
	}
	if manifest.ID != "domains.cocreate" || len(manifest.Units) != 10 {
		t.Fatalf("unexpected manifest id=%q units=%d", manifest.ID, len(manifest.Units))
	}

	var declaredRoutes []string
	for _, u := range manifest.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				declaredRoutes = append(declaredRoutes, c.IDs...)
			}
		}
	}
	slices.Sort(routes.ids)
	slices.Sort(declaredRoutes)
	if !slices.Equal(routes.ids, declaredRoutes) {
		t.Fatalf("route mismatch between RegisterHTTP (%v) and extension.json (%v)", routes.ids, declaredRoutes)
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
	var openAPIRoutes []string
	for p, methods := range doc.Paths {
		for m := range methods {
			openAPIRoutes = append(openAPIRoutes, strings.ToUpper(m)+" "+p)
		}
	}
	slices.Sort(openAPIRoutes)
	if !slices.Equal(declaredRoutes, openAPIRoutes) {
		t.Fatalf("route mismatch between extension.json (%v) and openapi.yaml (%v)", declaredRoutes, openAPIRoutes)
	}

	localeDir := filepath.Join("internal", "locales")
	for _, file := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(localeDir, file)); err != nil {
			t.Fatalf("missing locale file %s: %v", file, err)
		}
	}
	keys, err := expression.ValidateCatalog("cocreate", os.DirFS(localeDir))
	if err != nil {
		t.Fatalf("ValidateCatalog(cocreate): %v", err)
	}
	if len(keys) != 36 {
		t.Fatalf("expected 36 cocreate locale keys, got %d", len(keys))
	}
}
