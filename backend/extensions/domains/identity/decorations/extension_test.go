package decorations

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/api"
)

type stubStore struct {
	api.Store
	anonymized string
}

func (s *stubStore) AnonymizeAccount(_ context.Context, accountID string) error {
	s.anonymized = accountID
	return nil
}

func (s *stubStore) ExportAccountData(context.Context, string) ([]byte, error) {
	return []byte(`{"backpack":[]}`), nil
}

type captureCleanup struct{ hook content.CleanupHook }

func (c *captureCleanup) AddCleanupHook(h content.CleanupHook) error {
	c.hook = h
	return nil
}

type captureExport struct{ src content.ExportSource }

func (c *captureExport) AddExportSource(s content.ExportSource) error {
	c.src = s
	return nil
}

func TestRegisterCleanupAndExportHooks(t *testing.T) {
	st := &stubStore{}
	cleanup := &captureCleanup{}
	if err := RegisterCleanup(CleanupInputs{Store: st, Out: cleanup}); err != nil {
		t.Fatal(err)
	}
	if cleanup.hook.ID != "decorations" {
		t.Fatalf("unexpected cleanup ID: %q", cleanup.hook.ID)
	}
	if err := cleanup.hook.AnonymizeAccount(context.Background(), "acct-7"); err != nil || st.anonymized != "acct-7" {
		t.Fatalf("cleanup hook did not invoke store: err=%v anonymized=%q", err, st.anonymized)
	}

	exp := &captureExport{}
	if err := RegisterExport(ExportInputs{Store: st, Out: exp}); err != nil {
		t.Fatal(err)
	}
	if exp.src.ID != "decorations" || exp.src.Filename != "user-decorations.json" {
		t.Fatalf("unexpected export source: %+v", exp.src)
	}
	raw, err := exp.src.Export(context.Background(), "acct-7")
	if err != nil || string(raw) != `{"backpack":[]}` {
		t.Fatalf("unexpected export data: %q err=%v", string(raw), err)
	}
}

func TestBindStoreProvidesCrossLeafGrantPort(t *testing.T) {
	out, err := BindStore(StoreInputs{})
	if err != nil {
		t.Fatalf("BindStore: %v", err)
	}
	if out.Store == nil || out.Equipped == nil || out.Stickers == nil || out.Grants == nil {
		t.Fatalf("expected all StoreOutputs populated: %+v", out)
	}

	// Verify structural assignability for a sibling leaf declaring local unnamed struct aliases.
	type siblingCatalogSummary = struct {
		ItemID     string
		Slot       string
		Name       string
		AssetKey   string
		ColorHex   string
		FreeForAll bool
		Active     bool
	}
	type siblingGrantInput = struct {
		AccountID    string
		ItemIDs      []string
		DurationDays int
		Source       string
		Now          int64
	}
	type siblingGrantResult = struct {
		ItemID    string
		Slot      string
		GrantedAt int64
		ExpiresAt int64
	}
	type siblingGrantPort interface {
		BatchCatalogItems(ctx context.Context, itemIDs []string) (map[string]siblingCatalogSummary, error)
		GrantItems(ctx context.Context, in siblingGrantInput) ([]siblingGrantResult, error)
		RevokeItems(ctx context.Context, accountID string, itemIDs []string) (int, error)
	}

	var port siblingGrantPort = out.Grants
	got, err := port.BatchCatalogItems(context.Background(), nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty BatchCatalogItems through sibling port: got=%+v err=%v", got, err)
	}
}
