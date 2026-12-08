package vanity_test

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
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity"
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

type captureUnits struct{ items []host.Unit }

func (c *captureUnits) Add(u host.Unit) error { c.items = append(c.items, u); return nil }

type captureRoutes struct{ ids []string }

func (c *captureRoutes) AddRoute(r transport.Route) error { c.ids = append(c.ids, r.ID); return nil }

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

func TestVanityExtensionRegistrationAcyclicSplitAndManifestParity(t *testing.T) {
	setups := &captureSetups{}
	if err := vanity.RegisterSetup(vanity.SetupInputs{Schemas: setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "vanity" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}
	ds := datastoretest.NewStore(t, "domains.vanity", setups.items[0])

	schemas := &captureSchemas{}
	if err := vanity.RegisterSchema(vanity.SchemaInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "vanity" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}

	units := &captureUnits{}
	polOut, err := vanity.BindAllocatorPolicy(vanity.AllocatorPolicyInputs{Store: ds, Units: units})
	if err != nil || polOut.IDPolicy == nil || polOut.Reloader == nil || len(units.items) != 1 || units.items[0].ID != "domains.vanity.allocator-policy" {
		t.Fatalf("BindAllocatorPolicy: out=%+v units=%+v err=%v", polOut, units.items, err)
	}
	// Verify unnamed interface compatibility required by accounts.store.
	var unnamed interface{ NextEligible(int64) int64 } = polOut.IDPolicy
	if got := unnamed.NextEligible(42); got != 42 {
		t.Fatalf("empty IDPolicy.NextEligible(42) = %d, want 42", got)
	}

	stOut, err := vanity.BindStore(vanity.StoreInputs{Store: ds})
	if err != nil || stOut.Store == nil {
		t.Fatalf("BindStore: %+v err=%v", stOut, err)
	}

	routes := &captureRoutes{}
	if err := vanity.RegisterHTTP(vanity.RouteInputs{
		Routes:   routes,
		Store:    stOut.Store,
		Reloader: polOut.Reloader,
		Guard:    noopGuard{},
	}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	exports := &captureExports{}
	if err := vanity.RegisterExport(vanity.ExportInputs{Store: stOut.Store, Sources: exports}); err != nil || len(exports.items) != 1 || exports.items[0].ID != "vanity" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.items, err)
	}

	cleanups := &captureCleanup{}
	if err := vanity.RegisterCleanup(vanity.CleanupInputs{Store: stOut.Store, Hooks: cleanups}); err != nil || len(cleanups.items) != 1 || cleanups.items[0].ID != "vanity" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.items, err)
	}

	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var manifest struct {
		Units []struct {
			ID       string `json:"id"`
			Requires []struct {
				Name string `json:"name"`
			} `json:"requires"`
			Contributes []struct {
				Slot string   `json:"slot"`
				IDs  []string `json:"ids"`
			} `json:"contributes"`
		} `json:"units"`
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("parse extension.json: %v", err)
	}

	// Enforce mandatory acyclic 2-unit split: allocator-policy MUST NOT depend on accounts.* or videos.*.
	foundPolicyUnit := false
	var declaredRoutes []string
	for _, u := range manifest.Units {
		if u.ID == "domains.vanity.allocator-policy" {
			foundPolicyUnit = true
			for _, req := range u.Requires {
				if req.Name != "datastore.store" && req.Name != "time.clock" {
					t.Fatalf("allocator-policy must only require datastore.store/time.clock; found forbidden require %q", req.Name)
				}
			}
		}
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				declaredRoutes = append(declaredRoutes, c.IDs...)
			}
		}
	}
	if !foundPolicyUnit {
		t.Fatal("missing domains.vanity.allocator-policy unit in extension.json")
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
	keys, err := expression.ValidateCatalog("vanity", os.DirFS(localeDir))
	if err != nil {
		t.Fatalf("ValidateCatalog(vanity): %v", err)
	}
	if len(keys) == 0 {
		t.Fatal("expected non-empty vanity locale catalog")
	}
}
