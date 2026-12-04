package mongo

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store/mongo"

	"testing"
)

type unavailable struct{ err error }

func (f unavailable) ForSession(context.Context, string, string) (persistence.RuleSet, error) {
	return persistence.RuleSet{}, f.err
}
func TestRegisteredReadPropagatesVisibilityFailure(t *testing.T) {
	failure := errors.New("visibility unavailable")
	r, err := BindPage(PageInputs{Blocking: unavailable{failure}})
	if err != nil {
		t.Fatal(err)
	}
	rows, count, err := r.Page(t.Context(), 13, 1, 10, "viewer", "proof")
	if count != 0 {
		t.Fatal(count)
	}
	if !errors.Is(err, failure) || rows != nil {
		t.Fatal(rows, err)
	}
}
