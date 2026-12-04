package mongotest

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func PrivateDir(t testing.TB) string {
	t.Helper()
	return testcheckout.PrivateDir(t)
}
