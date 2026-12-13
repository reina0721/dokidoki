package main

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestInvalidSelectedConfigurationExitsBeforeStarting(t *testing.T) {
	testcheckout.RejectCommandConfig(t, main, "accountops", "ACCOUNTS_OPS_ACTION")
}
