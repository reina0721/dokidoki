package store_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

type rules = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}
type anonymous struct{}

func (anonymous) ForHint(context.Context, int64, string) (rules, error) { return rules{}, nil }
func TestRegisteredReadReturnsPresentEmptyList(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	a := mongoadapters.ForDatabase(db)
	var apiReader api.PageReader
	var err error
	apiReader, err = danmaku.BindPage(danmaku.PageInputs{Connection: a.Connection(), Blocking: anonymous{}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := apiReader.Page(ctx, 8, 0, "")
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}
