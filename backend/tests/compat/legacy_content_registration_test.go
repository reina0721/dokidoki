package compat_test

import (
	"os/exec"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

// Keep the full historical embedder outside the dependencies of reduced products.
func TestLegacyContentRegistrationEntrypoints(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "./testdata/contentlegacy")
	cmd.Env = testcheckout.BuildEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("external content embedder: %v\n%s", err, out)
	}
}
