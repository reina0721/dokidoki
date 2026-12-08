package maintenance

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type spyInspector struct {
	collections map[string]int
}

func (s *spyInspector) Inspect(_ context.Context, collection string) (datastore.CollectionStats, error) {
	if s.collections == nil {
		s.collections = map[string]int{}
	}
	s.collections[collection]++
	var indexes []datastore.IndexInfo
	for _, p := range promotionPlans {
		if p.Collection == collection {
			indexes = append(indexes, datastore.IndexInfo{
				Name:   p.ID,
				Unique: p.Unique,
				Keys:   p.Keys,
			})
		}
	}
	return datastore.CollectionStats{
		Name:    collection,
		Count:   3,
		Indexes: indexes,
	}, nil
}

func TestInspectionCoversAllPromotionsCollections(t *testing.T) {
	spy := &spyInspector{}
	insp := inspection(spy)
	if insp.ID != "promotions" || insp.Version != 1 {
		t.Fatalf("unexpected inspection header: %+v", insp)
	}
	findings, err := insp.Inspect(context.Background())
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if len(promotionPlans) != 11 {
		t.Fatalf("expected 11 index plans, got %d", len(promotionPlans))
	}
	if len(spy.collections) != 7 {
		t.Fatalf("expected 7 promotions collections inspected, got %d", len(spy.collections))
	}
	present := 0
	for _, f := range findings {
		if !f.Valid() {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.missing" {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
		if f.Class == "index.present" {
			present++
		}
	}
	if present != 11 {
		t.Fatalf("expected 11 index.present findings, got %d", present)
	}
}
