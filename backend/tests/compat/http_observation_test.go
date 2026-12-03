package compat_test

import (
	"bytes"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

// TestGeneratedHTTPObservation exercises the actual product binders in a
// temporary checkout. All request, log, writer-shape and probe-worker
// assertions are in tests/compat/testdata/httpobservation/tests/observationwire.
func TestGeneratedHTTPObservation(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := filepath.Join(root, "tests/compat/testdata/httpobservation")
	copyDir := func(dst, src string) {
		t.Helper()
		if err := testcheckout.Copy(dst, src); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p string, b []byte) {
		t.Helper()
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) []byte {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// No production checkout or catalog is mutated. Compile only the isolated
	// behavioral tests, keeping the module's existing dependency pins.
	for _, p := range []string{"extensions", "kernel", "contracts", "tools/extcatalog"} {
		copyDir(filepath.Join(dir, p), filepath.Join(root, p))
	}
	write(filepath.Join(dir, "go.mod"), read(filepath.Join(root, "go.mod")))
	write(filepath.Join(dir, "go.sum"), read(filepath.Join(root, "go.sum")))
	copyDir(filepath.Join(dir, "tests"), filepath.Join(source, "tests"))
	for _, p := range []string{"system/http", "domains/identity/accounts", "domains/site/probes", "domains/site/stagingsecrets"} {
		dst := filepath.Join(dir, "extensions", p)
		src := filepath.Join(source, "extensions", p)
		var manifest spi.Manifest
		var units []spi.Declaration
		if err := manifestfile.Read(filepath.Join(dst, "extension.json"), &manifest); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(read(filepath.Join(src, "observation_units.json")), &units); err != nil {
			t.Fatal(err)
		}
		// The temporary HTTP and probe projections preserve the current owner's
		// slot contracts, including ownership checks and concrete contribution IDs.
		for i := range units {
			for _, owner := range manifest.Units {
				switch {
				case units[i].ID == "system.http.fixture-dispatch" && owner.ID == "system.http.accept":
					units[i].Accepts = owner.Accepts
				case units[i].ID == "domains.probes.fixture-routes" && owner.ID == "domains.probes.http":
					units[i].Contributes = owner.Contributes
				}
			}
		}
		manifest.Units = append(manifest.Units, units...)
		raw, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(dst, "extension.json"), raw)
		write(filepath.Join(dst, "observation_fixture.go"), read(filepath.Join(src, "observation_fixture.go")))
	}
	run := func(args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = dir
		cmd.Env = append(testcheckout.BuildEnv(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go %v: %v\n%s", args, err, out)
		}
		return out
	}
	run("mod", "edit", "-replace=github.com/reina0721/dokidoki/backend/kernel=./kernel", "-replace=github.com/reina0721/dokidoki/backend/contracts=./contracts")
	for _, profile := range []string{"httpbasic", "httpobserved"} {
		p := filepath.Join("extensions", "catalog", profile)
		copyDir(filepath.Join(dir, p), filepath.Join(source, p))
		run("run", "./tools/extcatalog", "generate", "-profile", profile)
		run("run", "./tools/extcatalog", "check", "-reverse", "-profile", profile)
	}
	out := run("test", "-count=1", "-v", "./tests/observationwire")
	// Ensure each old assertion group really ran in the private module.
	for _, name := range []string{"TestHTTPObservationAcrossDispatchAndRecovery", "TestHTTPRejectsUnregisteredLoggingSchema", "TestPanicAfterResponseCommitKeepsWireAndFaultCount", "TestSafeProductLoggerReceivesRegisteredDispatch", "TestHTTPMetricsOnActualResultBoundaries", "TestV1JSONReportsSingleSafeTransportFailure", "TestV1JSONObservesDisconnectedSocket", "TestHTTPObserverPreservesFailedWriterAndItsOptionalMethods", "TestUntypedHTTPCompletionSharesAccessTiming", "TestProbePanicKeepsExistingHTTPRecoveryAndWorker"} {
		if !bytes.Contains(out, []byte("--- PASS: "+name+" ")) {
			t.Fatalf("missing generated test %s", name)
		}
	}
	t.Logf("generated and reverse-checked both profiles\n%s", out)
}
