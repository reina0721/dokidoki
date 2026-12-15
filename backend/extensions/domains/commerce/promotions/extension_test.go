package promotions_test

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
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"go.yaml.in/yaml/v3"
)

type captureSetups struct{ items []datastore.SchemaSpec }

func (c *captureSetups) AddSchema(p datastore.SchemaSpec) error {
	c.items = append(c.items, p)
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

type captureSchedules struct{ items []jobs.ScheduleSpec }

func (c *captureSchedules) AddSchedule(s jobs.ScheduleSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureCollectors struct{ items []api.CollectorSpec }

func (c *captureCollectors) AddCollector(spec api.CollectorSpec) error {
	c.items = append(c.items, spec)
	return nil
}

type captureMedia struct{ items []media.Source }

func (c *captureMedia) AddSource(s media.Source) error { c.items = append(c.items, s); return nil }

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

type captureInspections struct{ items []maintenance.Inspection }

func (c *captureInspections) AddInspection(i maintenance.Inspection) error {
	c.items = append(c.items, i)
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
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{AuthMethod: access.AuthBearer}) }
}

type stubStore struct {
	api.Store
}

func (stubStore) CollectAnalytics(context.Context, string) (map[string]int64, error) {
	return map[string]int64{"promotions.revenue.gross_cents": 100}, nil
}
func (stubStore) ExportAccountData(context.Context, string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}
func (stubStore) CleanupAccountData(context.Context, string) error { return nil }

// Structural sibling interfaces verifying zero-import compatibility for exported ports.
type siblingFeedInjector interface {
	SelectSlots(ctx context.Context, req struct {
		Surface         string
		ViewerAccountID string
		Partition       string
		Kind            string
		YouthOnly       bool
		ViewerIsVIP     bool
		PageLimit       int
		PageOffset      int
		OrganicKeys     []string
		BlockedAuthors  []string
		BlockedTags     []string
		BlockedTopics   []string
		ExcludedKeys    []string
	}) ([]struct {
		InsertIndex     int
		CampaignID      string
		CreativeID      string
		AdvertiserUID   int64
		TargetKind      string
		TargetID        string
		Title           string
		Summary         string
		CoverURL        string
		LandingURL      string
		Badge           string
		DisclosureText  string
		ImpressionToken string
	}, error)
}

type siblingDisclosureReader interface {
	BatchWorkDisclosures(ctx context.Context, keys []string) (map[string]struct {
		ContainsCommercialPromotion bool
		DisclosureLabel             string
		BrandDealID                 string
		BrandName                   string
		Locked                      bool
	}, error)
}

func TestUnitsRegistrationAndStructuralPortParity(t *testing.T) {
	setups := &captureSetups{}
	if err := promotions.RegisterSetup(promotions.SetupInputs{Schemas: setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "promotions" || len(setups.items[0].Collections) != 7 {
		t.Fatalf("RegisterSetup failed: %+v err=%v", setups.items, err)
	}
	ds := datastoretest.NewStore(t, "domains.promotions", setups.items[0])

	schemas := &captureSchemas{}
	if err := promotions.RegisterSchema(promotions.SchemaInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "promotions" || len(schemas.items[0].Fields) != 14 {
		t.Fatalf("RegisterSchema failed: %+v err=%v", schemas.items, err)
	}

	out, err := promotions.BindStore(promotions.StoreInputs{})
	if err != nil {
		t.Fatalf("BindStore failed: %v", err)
	}
	var _ siblingFeedInjector = out.FeedInjector
	var _ siblingDisclosureReader = out.Disclosures

	routes := &captureRoutes{}
	if err := promotions.RegisterHTTP(promotions.RouteInputs{Routes: routes, Store: stubStore{}, Guard: noopGuard{}}); err != nil {
		t.Fatalf("RegisterHTTP failed: %v", err)
	}

	handlers := &captureHandlers{}
	schedules := &captureSchedules{}
	if err := promotions.RegisterWorker(promotions.WorkerInputs{Store: stubStore{}, Handlers: handlers, Schedules: schedules}); err != nil {
		t.Fatalf("RegisterWorker failed: %v", err)
	}
	if len(handlers.items) != 1 || handlers.items[0].ID != "promotions.auto-accept" || len(schedules.items) != 1 || schedules.items[0].ID != "promotions.auto-accept-schedule" {
		t.Fatalf("unexpected worker registrations: handlers=%+v schedules=%+v", handlers.items, schedules.items)
	}

	collectors := &captureCollectors{}
	if err := promotions.RegisterAnalytics(promotions.AnalyticsInputs{Store: stubStore{}, Collectors: collectors}); err != nil || len(collectors.items) != 1 || collectors.items[0].Name != "promotions" {
		t.Fatalf("RegisterAnalytics failed: %+v err=%v", collectors.items, err)
	}

	assets := &captureMedia{}
	if err := promotions.RegisterAssets(promotions.AssetInputs{Out: assets}); err != nil || len(assets.items) != 1 || assets.items[0].ID != "promotions" {
		t.Fatalf("RegisterAssets failed: %+v err=%v", assets.items, err)
	}

	exports := &captureExports{}
	if err := promotions.RegisterExport(promotions.ExportInputs{Store: stubStore{}, Sources: exports}); err != nil || len(exports.items) != 1 || exports.items[0].ID != "promotions" {
		t.Fatalf("RegisterExport failed: %+v err=%v", exports.items, err)
	}

	cleanup := &captureCleanup{}
	if err := promotions.RegisterCleanup(promotions.CleanupInputs{Store: stubStore{}, Hooks: cleanup}); err != nil || len(cleanup.items) != 1 || cleanup.items[0].ID != "promotions" {
		t.Fatalf("RegisterCleanup failed: %+v err=%v", cleanup.items, err)
	}

	insp := &captureInspections{}
	if err := promotions.RegisterIndexInspections(promotions.InspectionInputs{Store: ds, Out: insp}); err != nil || len(insp.items) != 1 || insp.items[0].ID != "promotions" {
		t.Fatalf("RegisterIndexInspections failed: %+v err=%v", insp.items, err)
	}
	findings, err := insp.items[0].Inspect(t.Context())
	if err != nil || len(findings) == 0 {
		t.Fatalf("index inspection failed: findings=%d err=%v", len(findings), err)
	}
	for _, f := range findings {
		if !f.Valid() {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.missing" {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
	}

	// Verify 1:1 parity between extension.json, registered routes, openapi.yaml, README.md, and locales.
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
		t.Fatalf("unmarshal extension.json: %v", err)
	}
	if manifest.ID != "domains.promotions" || len(manifest.Units) != 10 {
		t.Fatalf("unexpected manifest header: id=%q units=%d", manifest.ID, len(manifest.Units))
	}
	var manifestRoutes []string
	for _, u := range manifest.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				manifestRoutes = append(manifestRoutes, c.IDs...)
			}
		}
	}
	slices.Sort(manifestRoutes)
	gotRoutes := slices.Clone(routes.ids)
	slices.Sort(gotRoutes)
	if !slices.Equal(manifestRoutes, gotRoutes) {
		t.Fatalf("route parity mismatch:\nmanifest=%v\nregistered=%v", manifestRoutes, gotRoutes)
	}

	rawOA, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var oa struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawOA, &oa); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	var oaRoutes []string
	for p, methods := range oa.Paths {
		for m := range methods {
			oaRoutes = append(oaRoutes, strings.ToUpper(m)+" "+p)
		}
	}
	slices.Sort(oaRoutes)
	if !slices.Equal(manifestRoutes, oaRoutes) {
		t.Fatalf("openapi route mismatch:\nmanifest=%v\nopenapi=%v", manifestRoutes, oaRoutes)
	}

	keys, err := expression.ValidateCatalog("promotions", os.DirFS(filepath.Join("internal", "locales")))
	if err != nil {
		t.Fatalf("ValidateCatalog failed: %v", err)
	}
	if len(keys) < 50 {
		t.Fatalf("unexpected locale catalog size: %d", len(keys))
	}
}
