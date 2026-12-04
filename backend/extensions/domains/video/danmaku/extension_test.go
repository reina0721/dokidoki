package danmaku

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

func (f unavailable) ForHint(context.Context, int64, string) (rules, error) { return rules{}, f.err }
func TestRegisteredReadPropagatesVisibilityFailure(t *testing.T) {
	failure := errors.New("visibility unavailable")
	r, err := BindPage(PageInputs{Blocking: unavailable{failure}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := r.Page(t.Context(), 13, 5, "hint")
	if !errors.Is(err, failure) || rows != nil {
		t.Fatal(rows, err)
	}
}
