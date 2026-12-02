package list

import (
	"context"
	"errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
)

type rows struct{ err error }

func (s rows) List(context.Context, string) ([]bson.M, error) { return []bson.M{}, s.err }
func TestSuccessfulEmptyListAndFailedQueryHaveDifferentShapes(t *testing.T) {
	out := (Query{rows{}}).List(t.Context(), "owner")
	if !out.Success || out.Result.([]bson.M) == nil {
		t.Fatal(out)
	}
	out = (Query{rows{errors.New("read")}}).List(t.Context(), "owner")
	if out.Success || out.Result != nil {
		t.Fatal(out)
	}
}
