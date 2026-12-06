package contributions_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/contributions"
)

type stubStore struct {
	api.Store
	cleaned string
}

func (s *stubStore) ExportAccountData(_ context.Context, accountID string) (api.ExportBundle, error) {
	return api.ExportBundle{
		SearchHistory: []api.HistoryEntry{
			{
				TermID:          "t1",
				AccountID:       accountID,
				Query:           "dokidoki",
				NormalizedQuery: "dokidoki",
				SearchCount:     3,
				CreatedAt:       1000,
				UpdatedAt:       2000,
			},
		},
	}, nil
}

func (s *stubStore) CleanupAccountData(_ context.Context, accountID string) error {
	s.cleaned = accountID
	return nil
}

func TestExportAndCleanupContributions(t *testing.T) {
	st := &stubStore{}
	exp := contributions.NewExportSource(st)
	if exp.ID != "search" || exp.Filename != "search-export.json" {
		t.Fatalf("unexpected export metadata: %+v", exp)
	}
	raw, err := exp.Export(context.Background(), "acct-1")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	rows, ok := parsed["searchHistory"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("unexpected export payload: %s", raw)
	}

	hook := contributions.NewCleanupHook(st)
	if hook.ID != "search" {
		t.Fatalf("unexpected cleanup ID: %q", hook.ID)
	}
	if err := hook.AnonymizeAccount(context.Background(), "acct-1"); err != nil || st.cleaned != "acct-1" {
		t.Fatalf("CleanupAccountData: err=%v cleaned=%q", err, st.cleaned)
	}
}
