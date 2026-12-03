package compat_test

import (
	"os/exec"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestNativeRegistrationEntrypoints(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "./testdata/nativeidentity", "./testdata/filterconsumers")
	cmd.Env = testcheckout.BuildEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("external native registration: %v\n%s", err, out)
	}
}
