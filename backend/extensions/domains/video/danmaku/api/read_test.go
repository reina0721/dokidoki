package api_test

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type fragments struct{}

func (f fragments) DanmakuFilter(context.Context, int64, string) (mongo.Pipeline, bson.M, error) {
	return nil, nil, nil
}
func TestRegisteredReadReturnsPresentEmptyList(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	a := mongoadapters.ForDatabase(db)
	var apiReader api.Reader
	var err error
	apiReader, err = danmaku.RegisterRead(a, a, fragments{})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := apiReader.Danmaku(ctx, 8, 0, "")
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}
