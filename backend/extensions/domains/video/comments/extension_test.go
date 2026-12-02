package comments

import (
	"context"
	"errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type unavailable struct{ err error }

func (f unavailable) CommentFilter(context.Context, string, string) (mongo.Pipeline, bson.M, error) {
	return nil, nil, f.err
}

func TestRegisteredReadPropagatesVisibilityFailure(t *testing.T) {
	failure := errors.New("visibility unavailable")
	r, err := RegisterRead(nil, nil, unavailable{failure}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows, count, err := r.Comments(t.Context(), 13, 1, 10, "viewer", "proof")
	if count != 0 {
		t.Fatal(count)
	}
	if !errors.Is(err, failure) || rows != nil {
		t.Fatal(rows, err)
	}
}
