package arch_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

func TestServiceWithoutObservationSDKs(t *testing.T) {
	f := platformCheckout(t, "optional-observation")
	config, err := os.ReadFile(filepath.Join(f.dir, "extensions/catalog/serverfull/profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var full spi.Profile
	if err = json.Unmarshal(config, &full); err != nil {
		t.Fatal(err)
	}
	without := slices.DeleteFunc(full.Selected, func(s string) bool {
		return s == "system.observability.runtime" || s == "system.http.metrics"
	})
	f.remove("extensions/system/observability")
	writeRemovalProfile(f, "serverfull", without)
	regenerateRemovalProfile(f, "serverfull")
	f.catalog("check", "serverfull", 0)
	deps := strings.Fields(string(f.command("unselected SDK closure", "go", []string{"list", "-deps", "./cmd/server"}, 0)))
	for _, dep := range deps {
		if under(dep, "github.com/openzipkin/zipkin-go") || under(dep, "github.com/prometheus/client_golang") || under(dep, product+"/extensions/system/observability") {
			t.Fatal("unselected observation implementation in server build", dep)
		}
	}
	exe := filepath.Join(f.binDir, exeName("unobserved.test"))
	f.command("compile service without observation", "go", []string{"test", "-c", "-mod=readonly", "-o", exe, "./tests/compat/serverlifecycle"}, 0)
	result := f.command("start, serve probes and drain without observation", exe, []string{"-test.run", "^TestRunServesProbesAndStopsOnCancel$", "-test.v"}, 0, "DOKIDOKI_TEST_MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	if !strings.Contains(string(result), "--- PASS: TestRunServesProbesAndStopsOnCancel ") {
		t.Fatal("missing service lifecycle assertion")
	}
	writeMatrixEvidence(t, f.data.Case, f.data.Commands)
}
