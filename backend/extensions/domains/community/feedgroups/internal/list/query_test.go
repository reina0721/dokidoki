package list

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"testing"
)

type rows struct{ err error }

func (s rows) Groups(context.Context, string) ([]api.Group, error) { return []api.Group{}, s.err }
func TestSuccessfulEmptyListAndFailedQueryHaveDifferentShapes(t *testing.T) {
	out := (Query{rows{}}).List(t.Context(), "owner")
	if out.Err != nil || out.Rows == nil {
		t.Fatal(out)
	}
	out = (Query{rows{errors.New("read")}}).List(t.Context(), "owner")
	if out.Err == nil || out.Rows != nil {
		t.Fatal(out)
	}
}
