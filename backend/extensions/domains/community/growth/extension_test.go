package growth_test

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
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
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

type captureLevelGuards struct{ guard access.LevelGuard }

func (c *captureLevelGuards) AddLevelGuard(g access.LevelGuard) error { c.guard = g; return nil }

type captureRoutes struct{ ids []string }

func (c *captureRoutes) AddRoute(r transport.Route) error { c.ids = append(c.ids, r.ID); return nil }

type captureJobs struct{ handlers []jobs.HandlerSpec }

func (c *captureJobs) AddHandler(h jobs.HandlerSpec) error {
	c.handlers = append(c.handlers, h)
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

type stubStore struct {
	api.Store
	levels     map[string]int
	anonymized []string
}

func (s *stubStore) GetAccountLevel(_ context.Context, accountID string) (int, error) {
	return s.levels[accountID], nil
}
func (s *stubStore) ExportAccountData(_ context.Context, accountID string) (api.ExportBundle, error) {
	return api.ExportBundle{
		Account: &api.GrowthAccount{AccountID: accountID, UID: 1001, TotalExp: 500, Level: 2},
	}, nil
}
func (s *stubStore) CleanupAccountData(_ context.Context, accountID string) error {
	s.anonymized = append(s.anonymized, accountID)
	return nil
}

type stubRuntimeCfg struct{ raw []byte }

func (r stubRuntimeCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	if len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 1, true, nil
}

// Structural sibling interfaces matching growth.exp@1, growth.coins@1, growth.fan-medals@1 without importing api.
type siblingExpAwarder interface {
	AwardExp(ctx context.Context, accountID, action, refID string, now int64) (struct {
		Awarded        int64
		TotalExp       int64
		Level          int
		PreviousLevel  int
		Promoted       bool
		DailyRemaining int64
		Capped         bool
	}, error)
}

type siblingCoinLedger interface {
	Credit(ctx context.Context, in struct {
		AccountID      string
		Counterparty   string
		Amount         int64
		Reason         string
		RefKind        string
		RefID          string
		IdempotencyKey string
		Now            int64
	}) (struct {
		EntryID      string
		TxID         string
		BalanceAfter int64
		Idempotent   bool
	}, error)
	Debit(ctx context.Context, in struct {
		AccountID      string
		Counterparty   string
		Amount         int64
		Reason         string
		RefKind        string
		RefID          string
		IdempotencyKey string
		Now            int64
	}) (struct {
		EntryID      string
		TxID         string
		BalanceAfter int64
		Idempotent   bool
	}, error)
	GetBalance(ctx context.Context, accountID string) (struct {
		AccountID     string
		Balance       int64
		TotalCredited int64
		TotalDebited  int64
		Version       int64
		UpdatedAt     int64
	}, error)
}

type siblingFanMedals interface {
	BatchEquippedMedals(ctx context.Context, accountIDs []string) (map[string]struct {
		AccountID        string
		CreatorAccountID string
		CreatorUID       int64
		MedalName        string
		Level            int
		Intimacy         int64
		Active           bool
	}, error)
}

type siblingCoinEscrow interface {
	Hold(ctx context.Context, in struct {
		EscrowID       string
		PayerAccountID string
		Amount         int64
		Reason         string
		RefKind        string
		RefID          string
		IdempotencyKey string
		Now            int64
	}) (struct {
		EscrowID       string
		PayerAccountID string
		Amount         int64
		Reason         string
		RefKind        string
		RefID          string
		Status         string
		CreatedAt      int64
		SettledAt      int64
		Idempotent     bool
	}, error)
	Settle(ctx context.Context, in struct {
		EscrowID string
		Payouts  []struct {
			RecipientAccountID string
			Amount             int64
		}
		IdempotencyKey string
		Now            int64
	}) (struct {
		EscrowID       string
		PayerAccountID string
		Amount         int64
		Reason         string
		RefKind        string
		RefID          string
		Status         string
		CreatedAt      int64
		SettledAt      int64
		Idempotent     bool
	}, error)
	Refund(ctx context.Context, in struct {
		EscrowID       string
		IdempotencyKey string
		Now            int64
	}) (struct {
		EscrowID       string
		PayerAccountID string
		Amount         int64
		Reason         string
		RefKind        string
		RefID          string
		Status         string
		CreatedAt      int64
		SettledAt      int64
		Idempotent     bool
	}, error)
	GetEscrow(ctx context.Context, escrowID string) (struct {
		EscrowID       string
		PayerAccountID string
		Amount         int64
		Reason         string
		RefKind        string
		RefID          string
		Status         string
		CreatedAt      int64
		SettledAt      int64
		Idempotent     bool
	}, bool, error)
}

func TestAllUnitRegistrationsPortsAndLevelGuard(t *testing.T) {
	setups := &captureSetups{}
	if err := growth.RegisterSetup(growth.SetupInputs{Schemas: setups}); err != nil {
		t.Fatalf("RegisterSetup failed: %v", err)
	}
	if len(setups.items) != 1 || setups.items[0].ID != "growth" || len(setups.items[0].Collections) != 14 {
		t.Fatalf("unexpected setup schema: %+v", setups.items)
	}

	schemas := &captureSchemas{}
	if err := growth.RegisterSchema(growth.SchemaInputs{Schemas: schemas}); err != nil {
		t.Fatalf("RegisterSchema failed: %v", err)
	}
	if len(schemas.items) != 1 || schemas.items[0].Namespace != "growth" || len(schemas.items[0].Fields) == 0 {
		t.Fatalf("unexpected schema registration: %+v", schemas.items)
	}

	out, err := growth.BindStore(growth.StoreInputs{})
	if err != nil || out.Store == nil || out.Exp == nil || out.Coins == nil || out.FanMedals == nil || out.Escrow == nil {
		t.Fatalf("BindStore failed: out=%+v err=%v", out, err)
	}

	// Verify compile-time structural compatibility of all 4 narrow exported ports.
	var _ siblingExpAwarder = out.Exp
	var _ siblingCoinLedger = out.Coins
	var _ siblingFanMedals = out.FanMedals
	var _ siblingCoinEscrow = out.Escrow

	if !api.ValidCoinReason(api.CoinReasonVIPMonthlyGrant) || api.ValidSpendReason(api.CoinReasonVIPMonthlyGrant) {
		t.Fatalf("vip_monthly_grant reason classification mismatch")
	}

	// Level guard evaluates default & overridden runtimecfg thresholds.
	st := &stubStore{levels: map[string]int{"lv1-user": 1, "lv3-user": 3, "lv4-user": 4}}
	lgSink := &captureLevelGuards{}
	if err := growth.RegisterLevelGuard(growth.LevelGuardInputs{
		Store:       st,
		RuntimeCfg:  stubRuntimeCfg{raw: []byte(`{"actionLevelRequirements":{"danmaku_advanced":3,"jury_apply":4,"custom_gate":2}}`)},
		LevelGuards: lgSink,
	}); err != nil {
		t.Fatalf("RegisterLevelGuard failed: %v", err)
	}
	if lgSink.guard == nil {
		t.Fatal("expected non-nil LevelGuard")
	}
	if ok, req, cur, err := lgSink.guard(t.Context(), "lv1-user", "danmaku_advanced"); err != nil || ok || req != 3 || cur != 1 {
		t.Fatalf("lv1 should be denied danmaku_advanced: ok=%v req=%d cur=%d err=%v", ok, req, cur, err)
	}
	if ok, req, cur, err := lgSink.guard(t.Context(), "lv3-user", "danmaku_advanced"); err != nil || !ok || req != 3 || cur != 3 {
		t.Fatalf("lv3 should pass danmaku_advanced: ok=%v req=%d cur=%d err=%v", ok, req, cur, err)
	}
	if ok, req, cur, err := lgSink.guard(t.Context(), "lv3-user", "jury_apply"); err != nil || ok || req != 4 || cur != 3 {
		t.Fatalf("lv3 should be denied jury_apply: ok=%v req=%d cur=%d err=%v", ok, req, cur, err)
	}
	if ok, req, cur, err := lgSink.guard(t.Context(), "lv4-user", "jury_apply"); err != nil || !ok || req != 4 || cur != 4 {
		t.Fatalf("lv4 should pass jury_apply: ok=%v req=%d cur=%d err=%v", ok, req, cur, err)
	}
	if ok, req, _, err := lgSink.guard(t.Context(), "lv1-user", "unconfigured"); err != nil || !ok || req != 0 {
		t.Fatalf("unconfigured action should pass: ok=%v req=%d err=%v", ok, req, err)
	}

	// HTTP routes.
	routes := &captureRoutes{}
	if err := growth.RegisterHTTP(growth.RouteInputs{Routes: routes, Store: st, Guard: noopGuard{}}); err != nil {
		t.Fatalf("RegisterHTTP failed: %v", err)
	}
	if len(routes.ids) != 33 {
		t.Fatalf("expected 33 registered routes, got %d", len(routes.ids))
	}

	// Heavy annual worker.
	jobSink := &captureJobs{}
	if err := growth.RegisterAnnualWorker(growth.AnnualWorkerInputs{Store: st, Handlers: jobSink}); err != nil {
		t.Fatalf("RegisterAnnualWorker failed: %v", err)
	}
	if len(jobSink.handlers) != 1 || jobSink.handlers[0].ID != "growth.generate-annual-report" || jobSink.handlers[0].Queue != jobs.QueueHeavy {
		t.Fatalf("unexpected annual worker handler: %+v", jobSink.handlers)
	}

	// Export & Cleanup.
	expSink := &captureExports{}
	if err := growth.RegisterExport(growth.ExportInputs{Store: st, Sources: expSink}); err != nil {
		t.Fatalf("RegisterExport failed: %v", err)
	}
	if len(expSink.items) != 1 || expSink.items[0].ID != "growth" || expSink.items[0].Filename != "growth-export.json" {
		t.Fatalf("unexpected export source: %+v", expSink.items)
	}
	rawExport, err := expSink.items[0].Export(t.Context(), "acct-1")
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	var parsedExport map[string]any
	if err := json.Unmarshal(rawExport, &parsedExport); err != nil {
		t.Fatalf("export JSON invalid: %v", err)
	}
	if parsedExport["account"] == nil {
		t.Fatalf("expected account object in export JSON: %s", string(rawExport))
	}

	cleanupSink := &captureCleanup{}
	if err := growth.RegisterCleanup(growth.CleanupInputs{Store: st, Hooks: cleanupSink}); err != nil {
		t.Fatalf("RegisterCleanup failed: %v", err)
	}
	if len(cleanupSink.items) != 1 || cleanupSink.items[0].ID != "growth" {
		t.Fatalf("unexpected cleanup hook: %+v", cleanupSink.items)
	}
	if err := cleanupSink.items[0].AnonymizeAccount(t.Context(), "acct-gone"); err != nil {
		t.Fatalf("Cleanup failed: %v", err)
	}
	if !slices.Contains(st.anonymized, "acct-gone") {
		t.Fatalf("expected acct-gone in anonymized list: %v", st.anonymized)
	}
}

func TestManifestOpenAPIAndAllFiveLocalesParity(t *testing.T) {
	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ID    string `json:"id"`
		Units []struct {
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
	if m.ID != "domains.growth" {
		t.Fatalf("manifest id = %q, want domains.growth", m.ID)
	}
	var declared []string
	var hasEscrowPort bool
	for _, u := range m.Units {
		if u.ID == "domains.growth.store" {
			for _, p := range u.Provides {
				if p.Name == "growth.escrow" && p.Version == "1.0.0" && p.From == "out.Escrow" {
					hasEscrowPort = true
				}
			}
		}
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				declared = append(declared, c.IDs...)
			}
		}
	}
	if !hasEscrowPort {
		t.Fatal("domains.growth.store missing growth.escrow@1.0.0 from out.Escrow")
	}
	if len(declared) != 33 {
		t.Fatalf("expected 33 declared routes, got %d", len(declared))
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
	keys, err := expression.ValidateCatalog("growth", os.DirFS(locDir))
	if err != nil {
		t.Fatalf("ValidateCatalog failed: %v", err)
	}
	if len(keys) < 50 {
		t.Fatalf("expected >=50 validated locale keys, got %d", len(keys))
	}
}
