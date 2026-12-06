package main

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestSystemUpdaterRejectsMalformedTrustedKeysWithoutEchoingValue(t *testing.T) {
	testcheckout.RejectCommandConfig(t, main, "systemupdater", "UPDATE_TRUSTED_PUBLIC_KEYS")
}
