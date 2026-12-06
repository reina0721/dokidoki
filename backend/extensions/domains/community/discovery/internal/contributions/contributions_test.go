package contributions_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/contributions"
)

type stubStore struct {
	api.Store
	bundle    api.ExportBundle
	cleanedID string
}

func (s *stubStore) ExportAccountData(_ context.Context, _ string) (api.ExportBundle, error) {
	return s.bundle, nil
}

func (s *stubStore) CleanupAccountData(_ context.Context, accountID string) error {
	s.cleanedID = accountID
	return nil
}

func TestExportAndCleanupContributions(t *testing.T) {
	st := &stubStore{
		bundle: api.ExportBundle{
			Interactions: []api.Interaction{
				{ItemKey: "video:v1", Kind: "video", TargetID: "v1", Signal: "like", Weight: 3, CreatedAt: 1000},
			},
			NegativeSignals: []api.NegativeSignal{
				{FeedbackID: "fb-1", Action: api.FeedbackBlockTag, Tag: "spoiler", CreatedAt: 2000},
			},
			GeoItems: []api.GeoItem{
				{GeoItemID: "geo-1", Kind: "moment", TargetID: "m1", Title: "Cafe", CityCode: "110100", Lat: 39.9, Lng: 116.4, GeoHash5: "wx4g0", CreatedAt: 3000},
			},
		},
	}

	exp := contributions.NewExportSource(st)
	if exp.ID != "discovery" || exp.Filename != "discovery-export.json" {
		t.Fatalf("unexpected export source: %+v", exp)
	}
	raw, err := exp.Export(context.Background(), "acc-1")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if len(parsed["interactions"].([]any)) != 1 || len(parsed["negativeSignals"].([]any)) != 1 || len(parsed["geoItems"].([]any)) != 1 {
		t.Fatalf("unexpected export payload: %s", raw)
	}

	hook := contributions.NewCleanupHook(st)
	if hook.ID != "discovery" {
		t.Fatalf("unexpected cleanup hook id: %q", hook.ID)
	}
	if err := hook.AnonymizeAccount(context.Background(), "acc-1"); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if st.cleanedID != "acc-1" {
		t.Fatalf("cleanedID=%q, want acc-1", st.cleanedID)
	}
}
