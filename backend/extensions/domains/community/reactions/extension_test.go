package reactions

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
	"go.yaml.in/yaml/v3"
)

type stubStore struct {
	exported   []byte
	anonymized []string
}

func (s *stubStore) GetSummary(context.Context, string, string, string) (api.ReactionSummary, error) {
	return api.ReactionSummary{}, nil
}
func (s *stubStore) AddReaction(context.Context, api.ReactionMutationInput) (api.ReactionMutationResult, error) {
	return api.ReactionMutationResult{}, nil
}
func (s *stubStore) RemoveReaction(context.Context, api.ReactionMutationInput) (api.ReactionMutationResult, error) {
	return api.ReactionMutationResult{}, nil
}
func (s *stubStore) TipCoins(context.Context, api.TipCoinsInput) (api.TipCoinsResult, error) {
	return api.TipCoinsResult{}, nil
}
func (s *stubStore) Triple(context.Context, api.TripleInput) (api.TripleResult, error) {
	return api.TripleResult{}, nil
}
func (s *stubStore) GetWallet(context.Context, string, int64, int64) (api.CoinWallet, error) {
	return api.CoinWallet{}, nil
}
func (s *stubStore) ClaimDailyGrant(context.Context, string, int64, int64) (api.DailyGrantResult, error) {
	return api.DailyGrantResult{}, nil
}
func (s *stubStore) AdminGrantCoins(context.Context, api.AdminGrantInput) (api.AdminGrantResult, error) {
	return api.AdminGrantResult{}, nil
}
func (s *stubStore) ListMyLikes(context.Context, api.SelfHistoryQuery) ([]api.LikedWorkItem, int64, error) {
	return nil, 0, nil
}
func (s *stubStore) ListUserLikes(context.Context, api.PublicHistoryQuery) ([]api.LikedWorkItem, int64, error) {
	return nil, 0, nil
}
func (s *stubStore) GetWalletByUID(context.Context, int64, int64) (api.CoinWallet, error) {
	return api.CoinWallet{}, nil
}
func (s *stubStore) ListMyCoinHistory(context.Context, api.SelfHistoryQuery) ([]api.CoinHistoryItem, int64, error) {
	return nil, 0, nil
}
func (s *stubStore) ListUserCoinHistory(context.Context, api.PublicHistoryQuery) ([]api.CoinHistoryItem, int64, error) {
	return nil, 0, nil
}
func (s *stubStore) ExportAccountData(context.Context, string) ([]byte, error) {
	return s.exported, nil
}
func (s *stubStore) AnonymizeAccount(_ context.Context, accountID string) error {
	s.anonymized = append(s.anonymized, accountID)
	return nil
}

type captureSchemaSink struct{ schema datastore.SchemaSpec }

func (c *captureSchemaSink) AddSchema(s datastore.SchemaSpec) error { c.schema = s; return nil }

type captureExportSink struct{ src content.ExportSource }

func (c *captureExportSink) AddExportSource(s content.ExportSource) error { c.src = s; return nil }

type captureCleanupSink struct{ hook content.CleanupHook }

func (c *captureCleanupSink) AddCleanupHook(h content.CleanupHook) error { c.hook = h; return nil }

type stubCoinsLedger struct{}

func (stubCoinsLedger) Credit(_ context.Context, _ struct {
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

func (stubCoinsLedger) Debit(_ context.Context, _ struct {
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

func (stubCoinsLedger) GetBalance(_ context.Context, _ string) (struct {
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

func TestPassiveContributionsAndStoreBinding(t *testing.T) {
	schemaSink := &captureSchemaSink{}
	if err := RegisterSetup(SetupInputs{Schemas: schemaSink}); err != nil {
		t.Fatalf("RegisterSetup failed: %v", err)
	}
	if schemaSink.schema.ID != "reactions" || len(schemaSink.schema.Collections) != 5 {
		t.Fatalf("unexpected setup schema: %+v", schemaSink.schema)
	}

	out, err := BindStore(StoreInputs{})
	if err != nil || out.Store == nil {
		t.Fatalf("BindStore failed: out=%+v err=%v", out, err)
	}

	// Verify optional growth.coins@1 can be wired into BindStore.
	outWithCoins, err := BindStore(StoreInputs{Coins: stubCoinsLedger{}})
	if err != nil || outWithCoins.Store == nil {
		t.Fatalf("BindStore with optional Coins failed: out=%+v err=%v", outWithCoins, err)
	}

	st := &stubStore{exported: []byte(`{"reactions":[]}`)}

	exportSink := &captureExportSink{}
	if err := RegisterExport(ExportInputs{Store: st, Sources: exportSink}); err != nil {
		t.Fatalf("RegisterExport failed: %v", err)
	}
	if exportSink.src.ID != "reactions" || exportSink.src.Filename != "reactions-export.json" {
		t.Fatalf("unexpected export source: %+v", exportSink.src)
	}
	rawExport, err := exportSink.src.Export(t.Context(), "acct-1")
	if err != nil || string(rawExport) != `{"reactions":[]}` {
		t.Fatalf("unexpected export bytes: %q err=%v", string(rawExport), err)
	}

	cleanupSink := &captureCleanupSink{}
	if err := RegisterCleanup(CleanupInputs{Store: st, Hooks: cleanupSink}); err != nil {
		t.Fatalf("RegisterCleanup failed: %v", err)
	}
	if cleanupSink.hook.ID != "reactions" {
		t.Fatalf("unexpected cleanup hook id: %q", cleanupSink.hook.ID)
	}
	if err := cleanupSink.hook.AnonymizeAccount(t.Context(), "acct-bye"); err != nil {
		t.Fatalf("AnonymizeAccount failed: %v", err)
	}
	if !slices.Contains(st.anonymized, "acct-bye") {
		t.Fatalf("expected acct-bye in anonymized list: %v", st.anonymized)
	}
}

func TestManifestAndOpenAPIRouteParity(t *testing.T) {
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
	if m.ID != "domains.reactions" {
		t.Fatalf("manifest id = %q, want domains.reactions", m.ID)
	}
	var declared []string
	for _, u := range m.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				declared = append(declared, c.IDs...)
			}
		}
	}
	if len(declared) != 13 {
		t.Fatalf("expected 13 declared routes, got %d: %v", len(declared), declared)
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
}
