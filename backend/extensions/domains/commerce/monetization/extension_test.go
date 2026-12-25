package monetization_test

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
	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	maintenanceport "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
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

func (c *captureHandlers) AddHandler(h jobs.HandlerSpec) error { c.items = append(c.items, h); return nil }

type captureSchedules struct{ items []jobs.ScheduleSpec }

func (c *captureSchedules) AddSchedule(s jobs.ScheduleSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureCollectors struct {
	items []monetization.AnalyticsCollectorSpec
}

func (c *captureCollectors) AddCollector(s monetization.AnalyticsCollectorSpec) error {
	c.items = append(c.items, s)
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

type captureInspections struct{ items []maintenanceport.Inspection }

func (c *captureInspections) AddInspection(i maintenanceport.Inspection) error {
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
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}

type stubStore struct {
	api.Store
	cleaned []string
}

func (s *stubStore) CollectDayRevenueMetrics(_ context.Context, _ string) (api.DayRevenueMetrics, error) {
	return api.DayRevenueMetrics{GrossCents: 4200, PlatformFeeCents: 630, ActiveSponsorships: 3}, nil
}
func (s *stubStore) ExportAccountData(_ context.Context, accountID string) (api.ExportBundle, error) {
	return api.ExportBundle{Wallets: []api.Wallet{{AccountID: accountID, Currency: "CNY", BalanceCents: 500}}}, nil
}
func (s *stubStore) CleanupAccountData(_ context.Context, accountID string, _ int64) error {
	s.cleaned = append(s.cleaned, accountID)
	return nil
}

// Structural sibling contract matching commerce.settlement@1.0.0 without importing monetization/api.
type siblingSettlementPort interface {
	ChargeBuyer(ctx context.Context, in struct {
		OrderID            string
		BuyerAccountID     string
		RecipientAccountID string
		WorkKind           string
		WorkID             string
		Category           string
		AmountCents        int64
		Currency           string
		CommissionBps      int
		ExtraSplit         []struct {
			RecipientAccountID string
			Role               string
			AmountCents        int64
		}
		IdempotencyKey string
		Now            int64
	}) (struct {
		TxID              string
		OrderID           string
		Status            string
		GrossCents        int64
		PlatformFeeCents  int64
		NetCents          int64
		Currency          string
		BuyerBalanceAfter int64
		SplitApplied      bool
		Idempotent        bool
	}, error)
	FreezeEscrow(ctx context.Context, in struct {
		EscrowID       string
		PayerAccountID string
		Category       string
		RefID          string
		AmountCents    int64
		Currency       string
		IdempotencyKey string
		Now            int64
	}) (struct {
		TxID              string
		OrderID           string
		Status            string
		GrossCents        int64
		PlatformFeeCents  int64
		NetCents          int64
		Currency          string
		BuyerBalanceAfter int64
		SplitApplied      bool
		Idempotent        bool
	}, error)
	ReleaseEscrow(ctx context.Context, in struct {
		EscrowID           string
		RecipientAccountID string
		WorkKind           string
		WorkID             string
		CommissionBps      int
		AmountCents        int64
		IdempotencyKey     string
		Now                int64
	}) (struct {
		TxID              string
		OrderID           string
		Status            string
		GrossCents        int64
		PlatformFeeCents  int64
		NetCents          int64
		Currency          string
		BuyerBalanceAfter int64
		SplitApplied      bool
		Idempotent        bool
	}, error)
	RefundEscrow(ctx context.Context, in struct {
		EscrowID       string
		AmountCents    int64
		IdempotencyKey string
		Now            int64
	}) (struct {
		TxID              string
		OrderID           string
		Status            string
		GrossCents        int64
		PlatformFeeCents  int64
		NetCents          int64
		Currency          string
		BuyerBalanceAfter int64
		SplitApplied      bool
		Idempotent        bool
	}, error)
	GetWalletBalance(ctx context.Context, accountID, currency string) (int64, error)
}

func TestAllTenUnitRegistrationsAndStructuralPorts(t *testing.T) {
	// 1. Setup
	setups := &captureSetups{}
	if err := monetization.RegisterSetup(monetization.SetupInputs{Schemas: setups}); err != nil {
		t.Fatal(err)
	}
	if len(setups.items) != 1 || setups.items[0].ID != "monetization" || len(setups.items[0].Collections) != 13 {
		t.Fatalf("unexpected setup: %+v", setups.items)
	}

	// 2. Schema
	schemas := &captureSchemas{}
	if err := monetization.RegisterSchema(monetization.SchemaInputs{Schemas: schemas}); err != nil {
		t.Fatal(err)
	}
	if len(schemas.items) != 1 || schemas.items[0].Namespace != "monetization" || len(schemas.items[0].Fields) != 14 {
		t.Fatalf("unexpected schema: %+v", schemas.items)
	}

	// 3. Store + Settlement + Checkout
	storeOut, err := monetization.BindStore(monetization.StoreInputs{})
	if err != nil || storeOut.Store == nil || storeOut.Settlement == nil || storeOut.Checkout == nil {
		t.Fatalf("BindStore failed: out=%+v err=%v", storeOut, err)
	}
	var _ siblingSettlementPort = storeOut.Settlement
	var _ billing.CheckoutProvider = storeOut.Checkout

	// 4. Entitlements aggregator + passive provider sink
	providers := monetization.NewEntitlementProviders()
	var _ entitlement.ProviderSink = providers
	if err := providers.AddEntitlementProvider(entitlement.Provider{
		Name: "vip-test",
		CheckWorkAccess: func(_ context.Context, req entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, bool, error) {
			if req.RequiredGate == entitlement.GateVIPOnly && req.ViewerAccountID == "vip-1" {
				return entitlement.WorkAccessDecision{Allowed: true, Reason: "ok", MatchedSource: "vip"}, true, nil
			}
			return entitlement.WorkAccessDecision{}, false, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	eval, err := monetization.BindEntitlements(monetization.EntitlementsInputs{
		Providers: providers,
	})
	if err != nil || eval == nil {
		t.Fatalf("BindEntitlements failed: %v", err)
	}
	if dec, err := eval.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "vip-1", RequiredGate: entitlement.GateVIPOnly,
	}); err != nil || !dec.Allowed {
		t.Fatalf("entitlement delegation failed: %+v err=%v", dec, err)
	}

	// 5. HTTP
	st := &stubStore{}
	routes := &captureRoutes{}
	if err := monetization.RegisterHTTP(monetization.RouteInputs{
		Routes: routes, Store: st, Checkout: storeOut.Checkout, Guard: noopGuard{},
	}); err != nil {
		t.Fatal(err)
	}
	if len(routes.ids) != 33 {
		t.Fatalf("expected 33 HTTP routes, got %d", len(routes.ids))
	}

	// 6. Worker
	handlers := &captureHandlers{}
	schedules := &captureSchedules{}
	if err := monetization.RegisterWorker(monetization.WorkerInputs{
		Store: st, Handlers: handlers, Schedules: schedules,
	}); err != nil {
		t.Fatal(err)
	}
	if len(handlers.items) != 2 || len(schedules.items) != 2 {
		t.Fatalf("expected 2 handlers and 2 schedules, got %d / %d", len(handlers.items), len(schedules.items))
	}

	// 7. Analytics collector
	collectors := &captureCollectors{}
	if err := monetization.RegisterAnalytics(monetization.AnalyticsInputs{Store: st, Collectors: collectors}); err != nil {
		t.Fatal(err)
	}
	if len(collectors.items) != 1 || collectors.items[0].Name != "monetization" {
		t.Fatalf("unexpected analytics collector: %+v", collectors.items)
	}
	metrics, err := collectors.items[0].Collect(t.Context(), "2026-12-08")
	if err != nil || metrics["monetization.revenue.gross_cents"] != 4200 {
		t.Fatalf("unexpected analytics metrics: %+v err=%v", metrics, err)
	}

	// 8. Export
	exports := &captureExports{}
	if err := monetization.RegisterExport(monetization.ExportInputs{Store: st, Sources: exports}); err != nil {
		t.Fatal(err)
	}
	if len(exports.items) != 1 || exports.items[0].ID != "monetization" {
		t.Fatalf("unexpected export: %+v", exports.items)
	}
	rawExp, err := exports.items[0].Export(t.Context(), "acct-1")
	if err != nil || !strings.Contains(string(rawExp), "balanceCents") {
		t.Fatalf("export payload unexpected: %s err=%v", string(rawExp), err)
	}

	// 9. Cleanup
	cleanups := &captureCleanup{}
	if err := monetization.RegisterCleanup(monetization.CleanupInputs{Store: st, Hooks: cleanups}); err != nil {
		t.Fatal(err)
	}
	if err := cleanups.items[0].AnonymizeAccount(t.Context(), "acct-gone"); err != nil || !slices.Contains(st.cleaned, "acct-gone") {
		t.Fatalf("cleanup hook failed: cleaned=%v err=%v", st.cleaned, err)
	}

	// 10. Index inspections
	ds := datastoretest.NewStore(t, "domains.monetization", setups.items[0])
	insps := &captureInspections{}
	if err := monetization.RegisterIndexInspections(monetization.InspectionInputs{Store: ds, Out: insps}); err != nil {
		t.Fatal(err)
	}
	if len(insps.items) != 1 || insps.items[0].ID != "monetization" {
		t.Fatalf("unexpected inspection: %+v", insps.items)
	}
	findings, err := insps.items[0].Inspect(t.Context())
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
}

func TestManifestOpenAPIAndAllFiveLocalesParity(t *testing.T) {
	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Format int    `json:"format"`
		ID     string `json:"id"`
		Units  []struct {
			ID       string `json:"id"`
			Provides []struct {
				Name    string `json:"name"`
				Version string `json:"version"`
				From    string `json:"from"`
			} `json:"provides"`
			Contributes []struct {
				Slot string   `json:"slot"`
				IDs  []string `json:"ids"`
			} `json:"contributes"`
		} `json:"units"`
	}
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		t.Fatal(err)
	}
	if m.Format != 2 || m.ID != "domains.monetization" || len(m.Units) != 10 {
		t.Fatalf("unexpected manifest header/unit count: format=%d id=%q units=%d", m.Format, m.ID, len(m.Units))
	}

	var declared []string
	for _, u := range m.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				declared = append(declared, c.IDs...)
			}
		}
	}
	if len(declared) != 33 {
		t.Fatalf("expected 33 declared HTTP routes, got %d", len(declared))
	}

	rawSpec, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawSpec, &doc); err != nil {
		t.Fatal(err)
	}
	var documented []string
	for p, methods := range doc.Paths {
		for method := range methods {
			documented = append(documented, strings.ToUpper(method)+" "+p)
		}
	}
	slices.Sort(declared)
	slices.Sort(documented)
	if !slices.Equal(declared, documented) {
		t.Fatalf("OpenAPI route parity mismatch:\n  declared:   %v\n  documented: %v", declared, documented)
	}

	// Validate all 5 locale catalogs have 100% key parity.
	locDir := filepath.Join("internal", "locales")
	for _, loc := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(locDir, loc)); err != nil {
			t.Fatalf("missing locale file %s: %v", loc, err)
		}
	}
	keys, err := expression.ValidateCatalog("monetization", os.DirFS(locDir))
	if err != nil {
		t.Fatalf("ValidateCatalog failed: %v", err)
	}
	if len(keys) != 49 {
		t.Fatalf("expected 49 validated locale keys, got %d", len(keys))
	}
}
