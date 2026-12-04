package mongo

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store/mongo"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"testing"
)

type projections struct{}

func (projections) ForSession(context.Context, string, string) (persistence.RuleSet, error) {
	return persistence.RuleSet{}, nil
}
func (projections) ForHint(context.Context, int64, string) (persistence.RuleSet, error) {
	return persistence.RuleSet{}, nil
}
func (projections) PublicAuthorSourceV1() string  { return "fixture_authors" }
func (projections) IncomingBlockSourceV1() string { return "fixture_incoming" }
func TestRegisteredReadReturnsPresentEmptyList(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	a := mongoadapters.ForDatabase(db)
	var apiReader api.PageReader
	var err error
	apiReader, err = BindPage(PageInputs{Database: a, Documents: a, Blocking: projections{}, Incoming: projections{}, Profiles: projections{}})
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
