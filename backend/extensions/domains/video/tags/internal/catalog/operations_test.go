package catalog

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"testing"
)

type rejectingPattern struct{}

func (rejectingPattern) Classify(string) (bool, bool) { return false, false }

type createStore struct {
	Store
	failure error
	calls   int
}

func (s *createStore) Create(context.Context, []api.TagLanguage) (int64, error) {
	s.calls++
	return 12, s.failure
}
func TestCatalogChecksBeforeStoreAndPreservesCreationFailure(t *testing.T) {
	store := &createStore{}
	c := Catalog{Store: store, Patterns: rejectingPattern{}}
	if c.Search(t.Context(), "").State != InvalidInput || c.Search(t.Context(), "[").State != InvalidPattern || c.ByIDs(t.Context(), nil).State != InvalidInput || c.Create(t.Context(), nil).State != InvalidInput || store.calls != 0 {
		t.Fatal("rejected input reached the store")
	}
	langs := []api.TagLanguage{{Lang: "en"}}
	if got := c.Create(t.Context(), langs); got.State != Completed || got.ID != 12 || store.calls != 1 {
		t.Fatal(got)
	}
	store.failure = context.Canceled
	if got := c.Create(t.Context(), langs); got.State != StoreFailed || got.Err != context.Canceled || store.calls != 2 {
		t.Fatal(got)
	}
}
