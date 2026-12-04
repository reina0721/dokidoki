package arch_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestCommunityProjectionOwnership(t *testing.T) {
	const suite = "TestCommunityReadModels"
	cmd := exec.CommandContext(t.Context(), "go", "test", "-json", "-count=1", "-run", "^"+suite+"$", "./tests/arch/testdata/community-projections")
	cmd.Dir = projectRoot(t)
	cmd.Env = append(testcheckout.BuildEnv(), "DOKIDOKI_TEST_MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("community projection fixture: %v\n%s", err, output)
	}
	passed := map[string]bool{}
	dec := json.NewDecoder(bytes.NewReader(output))
	for {
		var event struct{ Action, Test string }
		err := dec.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if event.Action == "pass" {
			passed[event.Test] = true
		}
	}
	for _, name := range []string{suite, suite + "/manifest", suite + "/mongo", suite + "/sqlite"} {
		if !passed[name] {
			t.Fatalf("community projection fixture did not execute %s\n%s", name, output)
		}
	}
}
