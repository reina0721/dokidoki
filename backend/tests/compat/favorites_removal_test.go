package compat_test

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/optionalhttp"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"testing"
)

func TestOptionalFavoritesKeepsUnrelatedHTTP(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, 0)
	optionalhttp.Seed(t, db)
	server := fixtures.Start(t, "dev", db)
	optionalhttp.Assert(t, server.Client(), server.URL, db, true)
}
