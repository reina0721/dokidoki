package compat_test

import (
	"os"
	"os/exec"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestNativeRegistrationEntrypoints(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "./testdata/nativeidentity", "./testdata/filterconsumers", "./testdata/identitystorageembed")
	cmd.Env = append(testcheckout.BuildEnv(), "DOKIDOKI_TEST_MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("external native registration: %v\n%s", err, out)
	}
}
