package operations_test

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
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"go.yaml.in/yaml/v3"
)

type captureSetups struct{ items []datastore.SchemaSpec }

func (c *captureSetups) AddSchema(p datastore.SchemaSpec) error { c.items = append(c.items, p); return nil }

type captureSchemas struct{ items []runtimecfg.SchemaSpec }

func (c *captureSchemas) AddSchema(s runtimecfg.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureRoutes struct{ ids []string }

func (c *captureRoutes) AddRoute(r transport.Route) error { c.ids = append(c.ids, r.ID); return nil }

type captureJobHandlers struct{ items []jobs.HandlerSpec }

func (c *captureJobHandlers) AddHandler(h jobs.HandlerSpec) error {
	c.items = append(c.items, h)
	return nil
}

type captureJobSchedules struct{ items []jobs.ScheduleSpec }

func (c *captureJobSchedules) AddSchedule(s jobs.ScheduleSpec) error {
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
	anonymized []string
}

func (s *stubStore) ExportAccountData(_ context.Context, accountID string) (api.ExportBundle, error) {
	return api.ExportBundle{
		Tickets: []api.SupportTicket{
			{ID: "t-1", AccountID: accountID, Category: api.TicketCategoryBug, Subject: "Playback issue", Status: api.TicketStatusOpen},
		},
		TicketMessages: []api.SupportTicketMessage{
			{ID: "m-1", TicketID: "t-1", AuthorRole: api.TicketAuthorUser, Body: "Visible message", InternalNote: false},
			{ID: "m-secret", TicketID: "t-1", AuthorRole: api.TicketAuthorStaff, Body: "Internal staff note", InternalNote: true},
		},
		ContestEntries: []api.ContestEntry{
			{ID: "e-1", ContestID: "c-1", WorkType: "video", WorkRef: "vid-1", AuthorAccountID: accountID},
		},
	}, nil
}

func (s *stubStore) CleanupAccountData(_ context.Context, accountID string) error {
	s.anonymized = append(s.anonymized, accountID)
	return nil
}

// Structural sibling matching growth.coins@1.0.0 without cross-leaf import.
type siblingGrowthCoinsProvider struct{}

func (siblingGrowthCoinsProvider) Credit(_ context.Context, _ struct {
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
}, error) {
	return struct {
		EntryID      string
		TxID         string
		BalanceAfter int64
		Idempotent   bool
	}{}, nil
}

func (siblingGrowthCoinsProvider) Debit(_ context.Context, _ struct {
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
}, error) {
	return struct {
		EntryID      string
		TxID         string
		BalanceAfter int64
		Idempotent   bool
	}{}, nil
}

func (siblingGrowthCoinsProvider) GetBalance(_ context.Context, _ string) (struct {
	AccountID     string
	Balance       int64
	TotalCredited int64
	TotalDebited  int64
	Version       int64
	UpdatedAt     int64
}, error) {
	return struct {
		AccountID     string
		Balance       int64
		TotalCredited int64
		TotalDebited  int64
		Version       int64
		UpdatedAt     int64
	}{}, nil
}

func TestAllUnitRegistrationsExportRedactionAndCleanup(t *testing.T) {
	// Compile-time structural check for growth.coins@1.0.0.
	var _ operations.CoinLedger = siblingGrowthCoinsProvider{}

	setups := &captureSetups{}
	if err := operations.RegisterSetup(operations.SetupInputs{Schemas: setups}); err != nil {
		t.Fatalf("RegisterSetup failed: %v", err)
	}
	if len(setups.items) != 1 || setups.items[0].ID != "operations" || len(setups.items[0].Collections) != 9 {
		t.Fatalf("unexpected setup schema: %+v", setups.items)
	}

	schemas := &captureSchemas{}
	if err := operations.RegisterSchema(operations.SchemaInputs{Schemas: schemas}); err != nil {
		t.Fatalf("RegisterSchema failed: %v", err)
	}
	if len(schemas.items) != 1 || schemas.items[0].Namespace != "operations" || len(schemas.items[0].Fields) != 6 {
		t.Fatalf("unexpected schema registration: %+v", schemas.items)
	}

	out, err := operations.BindStore(operations.StoreInputs{Coins: siblingGrowthCoinsProvider{}})
	if err != nil || out.Store == nil {
		t.Fatalf("BindStore failed: out=%+v err=%v", out, err)
	}

	st := &stubStore{}
	routes := &captureRoutes{}
	if err := operations.RegisterHTTP(operations.RouteInputs{Routes: routes, Store: st, Guard: noopGuard{}}); err != nil {
		t.Fatalf("RegisterHTTP failed: %v", err)
	}
	if len(routes.ids) != 49 {
		t.Fatalf("expected 49 registered routes, got %d", len(routes.ids))
	}

	handlersSink := &captureJobHandlers{}
	schedulesSink := &captureJobSchedules{}
	if err := operations.RegisterWorker(operations.WorkerInputs{
		Store:     st,
		Handlers:  handlersSink,
		Schedules: schedulesSink,
	}); err != nil {
		t.Fatalf("RegisterWorker failed: %v", err)
	}
	if len(handlersSink.items) != 1 || handlersSink.items[0].ID != api.JobKindHealthSample {
		t.Fatalf("unexpected worker handlers: %+v", handlersSink.items)
	}
	if len(schedulesSink.items) != 1 || schedulesSink.items[0].ID != api.JobIDHealthSampleSched {
		t.Fatalf("unexpected worker schedules: %+v", schedulesSink.items)
	}

	// Export redacts staff internal notes defensively.
	expSink := &captureExports{}
	if err := operations.RegisterExport(operations.ExportInputs{Store: st, Sources: expSink}); err != nil {
		t.Fatalf("RegisterExport failed: %v", err)
	}
	if len(expSink.items) != 1 || expSink.items[0].ID != "operations" || expSink.items[0].Filename != "operations-export.json" {
		t.Fatalf("unexpected export source: %+v", expSink.items)
	}
	rawExport, err := expSink.items[0].Export(t.Context(), "acct-1")
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	if strings.Contains(string(rawExport), "Internal staff note") {
		t.Fatalf("staff internal note leaked into user export JSON: %s", string(rawExport))
	}
	var parsed map[string]any
	if err := json.Unmarshal(rawExport, &parsed); err != nil {
		t.Fatalf("export JSON invalid: %v", err)
	}
	msgs, ok := parsed["supportTicketMessages"].([]any)
	if !ok || len(msgs) != 1 {
		t.Fatalf("expected exactly 1 visible message in export, got %v", parsed["supportTicketMessages"])
	}

	cleanupSink := &captureCleanup{}
	if err := operations.RegisterCleanup(operations.CleanupInputs{Store: st, Hooks: cleanupSink}); err != nil {
		t.Fatalf("RegisterCleanup failed: %v", err)
	}
	if len(cleanupSink.items) != 1 || cleanupSink.items[0].ID != "operations" {
		t.Fatalf("unexpected cleanup hook: %+v", cleanupSink.items)
	}
	if err := cleanupSink.items[0].AnonymizeAccount(t.Context(), "acct-gone"); err != nil {
		t.Fatalf("Cleanup failed: %v", err)
	}
	if !slices.Contains(st.anonymized, "acct-gone") {
		t.Fatalf("expected acct-gone in anonymized accounts: %v", st.anonymized)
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
			ID          string `json:"id"`
			Contributes []struct {
				Slot string   `json:"slot"`
				IDs  []string `json:"ids"`
			} `json:"contributes"`
		} `json:"units"`
	}
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		t.Fatal(err)
	}
	if m.ID != "domains.operations" {
		t.Fatalf("manifest id = %q, want domains.operations", m.ID)
	}
	var declared []string
	for _, u := range m.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				declared = append(declared, c.IDs...)
			}
		}
	}
	if len(declared) != 49 {
		t.Fatalf("expected 49 declared routes, got %d", len(declared))
	}

	// Verify RegisterHTTP emits the exact same route IDs as extension.json.
	routes := &captureRoutes{}
	if err := operations.RegisterHTTP(operations.RouteInputs{Routes: routes, Store: &stubStore{}, Guard: noopGuard{}}); err != nil {
		t.Fatal(err)
	}
	sortedDecl := slices.Clone(declared)
	sortedReg := slices.Clone(routes.ids)
	slices.Sort(sortedDecl)
	slices.Sort(sortedReg)
	if !slices.Equal(sortedDecl, sortedReg) {
		t.Fatalf("manifest vs RegisterHTTP route mismatch:\n  manifest: %v\n  register: %v", sortedDecl, sortedReg)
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
	slices.Sort(documented)
	if !slices.Equal(sortedDecl, documented) {
		t.Fatalf("OpenAPI route parity mismatch:\n  declared:   %v\n  documented: %v", sortedDecl, documented)
	}

	// Validate all 5 locale catalogs have 100% key and placeholder parity.
	locDir := filepath.Join("internal", "locales")
	for _, loc := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(locDir, loc)); err != nil {
			t.Fatalf("missing locale file %s: %v", loc, err)
		}
	}
	keys, err := expression.ValidateCatalog("operations", os.DirFS(locDir))
	if err != nil {
		t.Fatalf("ValidateCatalog failed: %v", err)
	}
	if len(keys) != 27 {
		t.Fatalf("expected 27 validated locale keys, got %d: %v", len(keys), keys)
	}
}
