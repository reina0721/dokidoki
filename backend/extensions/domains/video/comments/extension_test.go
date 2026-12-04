package comments

import (
	"context"
	"errors"

	"testing"
)

type unavailable struct{ err error }

type rules = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

func (f unavailable) ForSession(context.Context, string, string) (rules, error) {
	return rules{}, f.err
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
