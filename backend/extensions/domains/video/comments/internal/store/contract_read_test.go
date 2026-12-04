package store_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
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

func (anonymous) ForSession(context.Context, string, string) (rules, error) { return rules{}, nil }
func TestRegisteredReadReturnsPresentEmptyList(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	a := mongoadapters.ForDatabase(db)
	var apiReader api.PageReader
	var err error
	apiReader, err = comments.BindPage(comments.PageInputs{Connection: a.Connection(), Blocking: anonymous{}})
	if err != nil {
		t.Fatal(err)
	}
	rows, count, err := apiReader.Page(ctx, 8, 1, 3, "", "")
	if count != 0 {
		t.Fatal(count)
	}
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}
