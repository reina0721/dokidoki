package api_test

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type fragments struct{}

func (f fragments) CommentFilter(context.Context, string, string) (mongo.Pipeline, bson.M, error) {
	return nil, nil, nil
}
func (f fragments) LookupByUUID(field, as string) bson.M {
	return bson.M{"$lookup": bson.M{"from": "user-infos", "localField": field, "foreignField": "UUID", "as": as}}
}
func TestRegisteredReadReturnsPresentEmptyList(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	a := mongoadapters.ForDatabase(db)
	var apiReader api.Reader
	var err error
	apiReader, err = comments.RegisterRead(a, a, fragments{}, fragments{})
	if err != nil {
		t.Fatal(err)
	}
	rows, count, err := apiReader.Comments(ctx, 8, 1, 3, "", "")
	if count != 0 {
		t.Fatal(count)
	}
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}
