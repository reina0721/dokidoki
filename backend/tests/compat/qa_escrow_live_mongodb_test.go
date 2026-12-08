//go:build mongodb

package compat_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestQAEscrowLiveTwoMongoServers(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, 0)
	first := fixtures.Start(t, "dev", db)
	second := fixtures.Start(t, "dev", db)
	checkEscrowRecovery(t, first, second)
}
