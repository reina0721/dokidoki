package main

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestMainRejectsInvalidConfiguration(t *testing.T) {
	testcheckout.RejectCommandConfig(t, main, "mediaworker", "LOG_LEVEL")
}
