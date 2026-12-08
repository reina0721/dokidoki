package studio_test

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
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio"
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

type captureJobs struct {
	handlers  []jobs.HandlerSpec
	schedules []jobs.ScheduleSpec
}

func (c *captureJobs) AddHandler(h jobs.HandlerSpec) error   { c.handlers = append(c.handlers, h); return nil }
func (c *captureJobs) AddSchedule(s jobs.ScheduleSpec) error { c.schedules = append(c.schedules, s); return nil }

type captureAssets struct{ items []media.Source }

func (c *captureAssets) AddSource(s media.Source) error { c.items = append(c.items, s); return nil }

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

func TestStudioExtensionRegistrationAndManifestParity(t *testing.T) {
	setups := &captureSetups{}
	if err := studio.RegisterSetup(studio.SetupInputs{Schemas: setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "studio" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}
	ds := datastoretest.NewStore(t, "domains.studio", setups.items[0])

	schemas := &captureSchemas{}
	if err := studio.RegisterSchema(studio.SchemaInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "studio" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}

	out, err := studio.BindStore(studio.StoreInputs{Store: ds})
	if err != nil || out.Store == nil || out.CreatorFilter == nil {
		t.Fatalf("BindStore: %+v err=%v", out, err)
	}

	routes := &captureRoutes{}
	if err := studio.RegisterHTTP(studio.RouteInputs{Routes: routes, Store: out.Store, Guard: noopGuard{}}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	hooks := studio.NewPublishHooks()
	wJobs := &captureJobs{}
	if err := studio.RegisterWorker(studio.WorkerInputs{Store: out.Store, PublishHooks: hooks, Handlers: wJobs, Schedules: wJobs}); err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}
	if len(wJobs.handlers) != 1 || wJobs.handlers[0].ID != "studio.publish-due" || len(wJobs.schedules) != 1 || wJobs.schedules[0].ID != "studio.publish-sweep" {
		t.Fatalf("unexpected worker contributions: %+v", wJobs)
	}

	heavyJobs := &captureJobs{}
	if err := studio.RegisterExportWorker(studio.ExportWorkerInputs{Store: out.Store, Handlers: heavyJobs}); err != nil {
		t.Fatalf("RegisterExportWorker: %v", err)
	}
	if len(heavyJobs.handlers) != 1 || heavyJobs.handlers[0].ID != "studio.export-report" || heavyJobs.handlers[0].Queue != jobs.QueueHeavy {
		t.Fatalf("unexpected export worker contribution: %+v", heavyJobs.handlers)
	}

	assets := &captureAssets{}
	if err := studio.RegisterAssets(studio.AssetInputs{Store: ds, Out: assets}); err != nil || len(assets.items) != 1 || assets.items[0].ID != "studio" {
		t.Fatalf("RegisterAssets: %+v err=%v", assets.items, err)
	}

	exports := &captureExports{}
	if err := studio.RegisterExport(studio.ExportInputs{Store: out.Store, Sources: exports}); err != nil || len(exports.items) != 1 || exports.items[0].ID != "studio" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.items, err)
	}

	cleanups := &captureCleanup{}
	if err := studio.RegisterCleanup(studio.CleanupInputs{Store: out.Store, Hooks: cleanups}); err != nil || len(cleanups.items) != 1 || cleanups.items[0].ID != "studio" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.items, err)
	}

	// Verify 1:1 route parity across RegisterHTTP, extension.json, and openapi.yaml!
	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var manifest struct {
		Units []struct {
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
	keys, err := expression.ValidateCatalog("studio", os.DirFS(localeDir))
	if err != nil {
		t.Fatalf("ValidateCatalog(studio): %v", err)
	}
	if len(keys) == 0 {
		t.Fatal("expected non-empty studio locale catalog")
	}
}
