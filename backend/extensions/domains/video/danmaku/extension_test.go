package danmaku

import (
	"context"
	"errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type unavailable struct{ err error }

func (f unavailable) DanmakuFilter(context.Context, int64, string) (mongo.Pipeline, bson.M, error) {
	return nil, nil, f.err
}

func TestRegisteredReadPropagatesVisibilityFailure(t *testing.T) {
	failure := errors.New("visibility unavailable")
	r, err := RegisterRead(nil, nil, unavailable{failure})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := r.Danmaku(t.Context(), 13, 5, "hint")
	if !errors.Is(err, failure) || rows != nil {
		t.Fatal(rows, err)
	}
}
