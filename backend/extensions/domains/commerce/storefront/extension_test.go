package storefront_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"go.yaml.in/yaml/v3"
)

type setupSink struct{ items []datastore.SchemaSpec }

func (s *setupSink) AddSchema(p datastore.SchemaSpec) error {
	s.items = append(s.items, p)
	return nil
}

type schemaSink struct{ items []runtimecfg.SchemaSpec }

func (s *schemaSink) AddSchema(sc runtimecfg.SchemaSpec) error {
	s.items = append(s.items, sc)
	return nil
}

type entitlementSink struct{ items []entitlement.Provider }

func (s *entitlementSink) AddEntitlementProvider(p entitlement.Provider) error {
	s.items = append(s.items, p)
	return nil
}

type routeSink struct{ ids []string }

func (s *routeSink) AddRoute(r transport.Route) error { s.ids = append(s.ids, r.ID); return nil }

type handlerSink struct{ ids []string }

func (s *handlerSink) AddHandler(h jobs.HandlerSpec) error { s.ids = append(s.ids, h.ID); return nil }

type scheduleSink struct{ ids []string }

func (s *scheduleSink) AddSchedule(sc jobs.ScheduleSpec) error {
	s.ids = append(s.ids, sc.ID)
	return nil
}

type collectorSink struct{ names []string }

func (s *collectorSink) AddCollector(spec api.AnalyticsCollectorSpec) error {
	s.names = append(s.names, spec.Name)
	return nil
}

type mediaSink struct{ ids []string }

func (s *mediaSink) AddSource(src media.Source) error { s.ids = append(s.ids, src.ID); return nil }

type exportSink struct{ ids []string }

func (s *exportSink) AddExportSource(src content.ExportSource) error {
	s.ids = append(s.ids, src.ID)
	return nil
}

type cleanupSink struct{ ids []string }

func (s *cleanupSink) AddCleanupHook(h content.CleanupHook) error {
	s.ids = append(s.ids, h.ID)
	return nil
}

type inspectSink struct{ ids []string }

func (s *inspectSink) AddInspection(i maintenance.Inspection) error {
	s.ids = append(s.ids, i.ID)
	return nil
}

type noopGuard struct{}

func (noopGuard) Optional(fn func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, nil) }
}
func (noopGuard) RequireSession(fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}
func (noopGuard) RequireActiveSession(fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}
func (noopGuard) RequirePermission(_ string, fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}
func (noopGuard) RequireBearerOnly(_ string, fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}

func TestAllElevenUnitsAndContractParity(t *testing.T) {
	var setups setupSink
	if err := storefront.RegisterSetup(storefront.SetupInputs{Schemas: &setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "storefront" || len(setups.items[0].Collections) != 10 {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}
	ds := datastoretest.NewStore(t, "domains.storefront", setups.items[0])

	var schemas schemaSink
	if err := storefront.RegisterSchema(storefront.SchemaInputs{Schemas: &schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "storefront" || len(schemas.items[0].Fields) != 12 {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}

	storeOut, err := storefront.BindStore(storefront.StoreInputs{Store: ds})
	if err != nil || storeOut.Store == nil {
		t.Fatalf("BindStore: %v", err)
	}

	var ents entitlementSink
	if err := storefront.RegisterEntitlementProvider(storefront.EntitlementProviderInputs{Store: ds, Providers: &ents}); err != nil || len(ents.items) != 1 || ents.items[0].Name != "storefront" {
		t.Fatalf("RegisterEntitlementProvider: %+v err=%v", ents.items, err)
	}

	var routes routeSink
	if err := storefront.RegisterHTTP(storefront.RouteInputs{Routes: &routes, Store: storeOut.Store, Guard: noopGuard{}}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	var handlers handlerSink
	var schedules scheduleSink
	if err := storefront.RegisterWorker(storefront.WorkerInputs{Store: storeOut.Store, Handlers: &handlers, Schedules: &schedules}); err != nil || len(handlers.ids) != 3 || len(schedules.ids) != 2 {
		t.Fatalf("RegisterWorker: handlers=%v schedules=%v err=%v", handlers.ids, schedules.ids, err)
	}

	var cols collectorSink
	if err := storefront.RegisterAnalytics(storefront.AnalyticsInputs{Store: storeOut.Store, Collectors: &cols}); err != nil || len(cols.names) != 1 || cols.names[0] != "storefront" {
		t.Fatalf("RegisterAnalytics: %v err=%v", cols.names, err)
	}

	var mediaOut mediaSink
	if err := storefront.RegisterAssets(storefront.AssetInputs{Store: ds, Out: &mediaOut}); err != nil || len(mediaOut.ids) != 1 || mediaOut.ids[0] != "storefront" {
		t.Fatalf("RegisterAssets: %v err=%v", mediaOut.ids, err)
	}

	var expOut exportSink
	if err := storefront.RegisterExport(storefront.ExportInputs{Store: storeOut.Store, Sources: &expOut}); err != nil || len(expOut.ids) != 1 || expOut.ids[0] != "storefront" {
		t.Fatalf("RegisterExport: %v err=%v", expOut.ids, err)
	}

	var cleanOut cleanupSink
	if err := storefront.RegisterCleanup(storefront.CleanupInputs{Store: storeOut.Store, Hooks: &cleanOut}); err != nil || len(cleanOut.ids) != 1 || cleanOut.ids[0] != "storefront" {
		t.Fatalf("RegisterCleanup: %v err=%v", cleanOut.ids, err)
	}

	var inspOut inspectSink
	if err := storefront.RegisterIndexInspections(storefront.InspectionInputs{Store: ds, Out: &inspOut}); err != nil || len(inspOut.ids) != 1 || inspOut.ids[0] != "storefront" {
		t.Fatalf("RegisterIndexInspections: %v err=%v", inspOut.ids, err)
	}

	// Verify extension.json manifest parses cleanly and matches registered HTTP routes 1:1.
	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var m struct {
		Format int    `json:"format"`
		ID     string `json:"id"`
		Units  []struct {
			ID          string `json:"id"`
			Contributes []struct {
				Slot string   `json:"slot"`
				IDs  []string `json:"ids"`
			} `json:"contributes"`
		} `json:"units"`
	}
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		t.Fatalf("parse extension.json: %v", err)
	}
	if m.Format != 2 || m.ID != "domains.storefront" || len(m.Units) != 11 {
		t.Fatalf("unexpected manifest header: format=%d id=%q units=%d", m.Format, m.ID, len(m.Units))
	}
	var manifestRoutes []string
	for _, u := range m.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				manifestRoutes = append(manifestRoutes, c.IDs...)
			}
		}
	}
	slices.Sort(manifestRoutes)
	regRoutes := slices.Clone(routes.ids)
	slices.Sort(regRoutes)
	if !slices.Equal(manifestRoutes, regRoutes) {
		t.Fatalf("manifest routes != registered routes:\nmanifest=%v\nregistered=%v", manifestRoutes, regRoutes)
	}

	// Verify OpenAPI paths match manifest routes 1:1.
	rawOA, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var oa struct {
		Paths map[string]map[string]struct {
			OperationID string `yaml:"operationId"`
			Summary     string `yaml:"summary"`
		} `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawOA, &oa); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	var oaRoutes []string
	seenOpIDs := map[string]bool{}
	for p, methods := range oa.Paths {
		for meth, op := range methods {
			rKey := strings.ToUpper(meth) + " " + p
			oaRoutes = append(oaRoutes, rKey)
			if op.OperationID == "" || op.Summary == "" {
				t.Errorf("openapi route %s missing operationId or summary", rKey)
			}
			if seenOpIDs[op.OperationID] {
				t.Errorf("duplicate operationId %q", op.OperationID)
			}
			seenOpIDs[op.OperationID] = true
		}
	}
	slices.Sort(oaRoutes)
	if !slices.Equal(oaRoutes, manifestRoutes) {
		t.Fatalf("openapi routes != manifest routes:\nopenapi=%v\nmanifest=%v", oaRoutes, manifestRoutes)
	}

	// Verify all 5 locales pass expression.ValidateCatalog with 100% parity.
	keys, err := expression.ValidateCatalog("storefront", os.DirFS(filepath.Join("internal", "locales")))
	if err != nil {
		t.Fatalf("locale catalog validation failed: %v", err)
	}
	if len(keys) == 0 {
		t.Fatal("expected non-empty storefront locale catalog")
	}

	// Verify README.md contains all 3 required sections and all 41 routes in '## 接口与鉴权'.
	rawReadme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	readmeText := string(rawReadme)
	for _, sec := range []string{"## 接口与鉴权", "## 能力详解与调用示例", "## 错误示范与排障"} {
		if !strings.Contains(readmeText, sec) {
			t.Errorf("README.md missing required section %q", sec)
		}
	}
	routeRe := regexp.MustCompile(`\b(GET|POST|PUT|PATCH|DELETE)\s+(/[^\s` + "`" + `|]+)`)
	secStart := strings.Index(readmeText, "## 接口与鉴权")
	secEnd := strings.Index(readmeText, "## 能力详解与调用示例")
	authSec := readmeText[secStart:secEnd]
	var docRoutes []string
	for _, match := range routeRe.FindAllStringSubmatch(authSec, -1) {
		docRoutes = append(docRoutes, match[1]+" "+match[2])
	}
	slices.Sort(docRoutes)
	docRoutes = slices.Compact(docRoutes)
	if !slices.Equal(docRoutes, manifestRoutes) {
		t.Fatalf("README routes != manifest routes:\nreadme=%v\nmanifest=%v", docRoutes, manifestRoutes)
	}
}
