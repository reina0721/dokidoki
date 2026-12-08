package moderation_test

import (
	"context"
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
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"go.yaml.in/yaml/v3"
)

type captureSetups struct{ items []datastore.SchemaSpec }

func (c *captureSetups) AddSchema(s datastore.SchemaSpec) error { c.items = append(c.items, s); return nil }

type captureSchemas struct{ items []runtimecfg.SchemaSpec }

func (c *captureSchemas) AddSchema(s runtimecfg.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureRoutes struct{ ids []string }

func (c *captureRoutes) AddRoute(r transport.Route) error { c.ids = append(c.ids, r.ID); return nil }

type captureCapGuards struct{ items []access.CapabilityGuard }

func (c *captureCapGuards) AddCapabilityGuard(g access.CapabilityGuard) error {
	c.items = append(c.items, g)
	return nil
}

type captureUnits struct{ items []host.Unit }

func (c *captureUnits) Add(u host.Unit) error { c.items = append(c.items, u); return nil }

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

func TestModerationExtensionRegistrationAndManifestParity(t *testing.T) {
	setups := &captureSetups{}
	if err := moderation.RegisterSetup(moderation.SetupInputs{Schemas: setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "moderation" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}
	ds := datastoretest.NewStore(t, "domains.moderation", setups.items[0])

	schemas := &captureSchemas{}
	if err := moderation.RegisterSchema(moderation.SchemaInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "moderation" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}

	storeOut, err := moderation.BindStore(moderation.StoreInputs{Store: ds})
	if err != nil || storeOut.Store == nil || storeOut.Demotion == nil {
		t.Fatalf("BindStore: %+v err=%v", storeOut, err)
	}

	capGuards := &captureCapGuards{}
	if err := moderation.RegisterCapabilityGuard(moderation.CapabilityGuardInputs{Store: storeOut.Store, Guards: capGuards}); err != nil || len(capGuards.items) != 1 {
		t.Fatalf("RegisterCapabilityGuard: %+v err=%v", capGuards.items, err)
	}

	targets := moderation.NewTargets()
	if err := targets.AddModerationTarget(content.ModerationTarget{
		TargetType: "video",
		Snapshot: func(context.Context, string) (content.ModerationSnapshot, bool, error) {
			return content.ModerationSnapshot{}, false, nil
		},
	}); err != nil {
		t.Fatalf("AddModerationTarget: %v", err)
	}

	units := &captureUnits{}
	eng, err := moderation.BindEngine(moderation.EngineInputs{
		Units:   units,
		Targets: targets,
		Store:   storeOut.Store,
	})
	if err != nil || eng == nil || len(units.items) != 1 || units.items[0].ID != "domains.moderation.engine" {
		t.Fatalf("BindEngine: eng=%v units=%+v err=%v", eng, units.items, err)
	}

	routes := &captureRoutes{}
	if err := moderation.RegisterHTTP(moderation.RouteInputs{
		Routes: routes,
		Engine: eng,
		Guard:  noopGuard{},
	}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	exports := &captureExports{}
	if err := moderation.RegisterExport(moderation.ExportInputs{Store: storeOut.Store, Sources: exports}); err != nil || len(exports.items) != 1 || exports.items[0].ID != "moderation" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.items, err)
	}

	cleanups := &captureCleanup{}
	if err := moderation.RegisterCleanup(moderation.CleanupInputs{Store: storeOut.Store, Hooks: cleanups}); err != nil || len(cleanups.items) != 1 || cleanups.items[0].ID != "moderation" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.items, err)
	}

	// Verify 1:1 route parity across RegisterHTTP, extension.json, and openapi.yaml!
	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var manifest struct {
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
		t.Fatalf("route mismatch between RegisterHTTP (%d) and extension.json (%d)", len(routes.ids), len(declaredRoutes))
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
		t.Fatalf("route mismatch between extension.json (%d) and openapi.yaml (%d)", len(declaredRoutes), len(openAPIRoutes))
	}

	// Verify all 5 locale files exist and pass strict expression.ValidateCatalog parity!
	localeDir := filepath.Join("internal", "locales")
	for _, file := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(localeDir, file)); err != nil {
			t.Fatalf("missing locale file %s: %v", file, err)
		}
	}
	keys, err := expression.ValidateCatalog("moderation", os.DirFS(localeDir))
	if err != nil {
		t.Fatalf("ValidateCatalog(moderation): %v", err)
	}
	if len(keys) == 0 {
		t.Fatal("expected non-empty moderation locale catalog")
	}
}
