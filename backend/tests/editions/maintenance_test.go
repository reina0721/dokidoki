package editions_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

type repairResult struct {
	ID                                 string
	Version                            int
	State                              string
	Checked, Pending, Changed, Invalid int64
}
type maintenanceOutput struct {
	wire          []byte
	Failure, Mode string
	Repairs       []repairResult
	Inspections   []struct {
		ID, Class string
		Count     int64
	}
	Retention []struct {
		Owner, View, Class string
		Count              int64
	}
	AsOf time.Time
}

type maintenanceProcess struct {
	mode           string
	cmd            *exec.Cmd
	stdout, stderr bytes.Buffer
}

func startMaintenance(t *testing.T, bin, mode string, env []string, prefixes ...string) *maintenanceProcess {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	p := &maintenanceProcess{mode: mode, cmd: exec.CommandContext(ctx, bin)}
	p.cmd.Dir = t.TempDir()
	p.cmd.Env = append(testcheckout.RuntimeEnv(), env...)
	for _, prefix := range prefixes {
		p.cmd.Env = append(p.cmd.Env, prefix+"MAINTENANCE_MODE="+mode)
		switch mode {
		case "retention":
			p.cmd.Env = append(p.cmd.Env, prefix+"MAINTENANCE_REPORT=accounts")
		case "plan", "verify", "apply":
			p.cmd.Env = append(p.cmd.Env, prefix+"MAINTENANCE_REPAIR=accounts.uid")
		}
	}
	p.cmd.Stdout, p.cmd.Stderr = &p.stdout, &p.stderr
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Also reap the child if launching its companion fails.
	t.Cleanup(func() {
		if p.cmd.ProcessState == nil {
			_ = p.cmd.Process.Kill()
			_ = p.cmd.Wait()
		}
	})
	return p
}

func (p *maintenanceProcess) wait(t *testing.T) (maintenanceOutput, int) {
	t.Helper()
	code := 0
	if err := p.cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			t.Fatalf("%s unexpected failure %v", p.mode, err)
		}
		code = exit.ExitCode()
	}
	var r maintenanceOutput
	r.wire = p.stdout.Bytes()
	if json.Unmarshal(r.wire, &r) != nil || r.Mode != p.mode || !bytes.HasSuffix(r.wire, []byte{'\n'}) || bytes.Count(r.wire, []byte{'\n'}) != 1 {
		t.Fatalf("%s invalid operator report (%d stdout, %d stderr bytes)", p.mode, p.stdout.Len(), p.stderr.Len())
	}
	if bytes.Contains(r.wire, []byte("fixture-secret")) || bytes.Contains(p.stderr.Bytes(), []byte("fixture-")) || bytes.Contains(p.stderr.Bytes(), []byte("mongodb://")) {
		t.Fatal("operator exposed fixture data")
	}
	if code != 0 {
		var d struct{ Profile, Phase string }
		if json.Unmarshal(p.stderr.Bytes(), &d) != nil || d.Profile != "datamaintain" || d.Phase != "run" {
			t.Fatal("incorrect failure diagnosis")
		}
	} else if p.stderr.Len() > 0 {
		t.Fatal("successful command emitted diagnostics")
	}
	return r, code
}

func verifyMissingReadOnlyDatabase(t *testing.T, bin string) {
	t.Helper()
	for _, mode := range []string{"", "inspect", "plan", "verify", "retention"} {
		for _, access := range []string{"", "writer", "reader"} {
			dir := t.TempDir()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			cmd := exec.CommandContext(ctx, bin)
			cmd.Dir = dir
			cmd.Env = append(testcheckout.RuntimeEnv(), "SQLITE_PATH="+filepath.Join(dir, "absent.db"))
			if mode != "" {
				cmd.Env = append(cmd.Env, "MAINTENANCE_MODE="+mode)
			}
			if access != "" {
				cmd.Env = append(cmd.Env, "SQLITE_MODE="+access)
			}
			err := cmd.Run()
			cancel()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				t.Fatalf("read-only action %q with access %q did not reject missing store", mode, access)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("read-only action %q with access %q created database artifacts", mode, access)
			}
		}
	}
}

func TestMaintenanceServerEditions(t *testing.T) {
	for _, edition := range []string{"sqlite", "mongo"} {
		t.Run(edition, func(t *testing.T) {
			bin := buildEditionCommand(t, edition, "data-maintenance", "datamaintain", filepath.Join("testdata", edition, "datamaintain.json"), []string{"extensions/system/maintenance", "extensions/system/maintenance/adapters/" + edition})
			if edition == "sqlite" {
				verifyMissingReadOnlyDatabase(t, bin)
			}
			db := operationsDatabase(t, edition)
			call := func(mode string, env []string, exitCode int) maintenanceOutput {
				t.Helper()
				r, code := startMaintenance(t, bin, mode, env, "").wait(t)
				if code != exitCode {
					t.Fatalf("%s exited %d, want %d", mode, code, exitCode)
				}
				return r
			}
			want := func(r maintenanceOutput, state string, pending, changed int64) {
				t.Helper()
				v := repairResult{"accounts.uid", 1, state, 1, pending, changed, 0}
				if r.Failure != "" || !slices.Equal(r.Repairs, []repairResult{v}) {
					t.Fatalf("%s: unexpected repair report %+v", r.Mode, r)
				}
			}
			// Provision the writer once, then restore business rows without a counter
			// or checkpoint. All observations below use independent reader processes.
			want(call("apply", db.Writer, 0), "clean", 0, 0)
			db.observe(t, "seed")
			inspect := call("inspect", db.Reader, 0)
			if !slices.ContainsFunc(inspect.Inspections, func(x struct {
				ID, Class string
				Count     int64
			}) bool {
				return x.ID == "accounts.uid" && x.Class != ""
			}) {
				t.Fatal("UID inspections missing")
			}
			plan := call("plan", db.Reader, 0)
			want(plan, "pending", 1, 0)
			archive, err := os.ReadFile(filepath.Join("..", "compat", "testdata", "cli", "maintenance.json"))
			if err != nil {
				t.Fatal(err)
			}
			var samples map[string]struct{ Stdout json.RawMessage }
			if err := json.Unmarshal(archive, &samples); err != nil {
				t.Fatal(err)
			}
			var frozen bytes.Buffer
			if err := json.Compact(&frozen, samples["plan"].Stdout); err != nil {
				t.Fatal(err)
			}
			frozen.WriteByte('\n')
			if !bytes.Equal(plan.wire, frozen.Bytes()) {
				t.Fatal("plan differs from the frozen CLI byte stream")
			}
			for _, prefixes := range [][]string{{"MONGO_"}, {"", "MONGO_"}} {
				other, code := startMaintenance(t, bin, "plan", db.Reader, prefixes...).wait(t)
				if code != 0 || !bytes.Equal(other.wire, frozen.Bytes()) {
					t.Fatal("legacy or dual config differs from the frozen plan")
				}
			}
			want(call("verify", db.Reader, 1), "pending", 1, 0)
			report := call("retention", db.Reader, 0)
			if report.AsOf.IsZero() || len(report.Retention) != 6 {
				t.Fatal("retention report incomplete")
			}
			for i, view := range []string{"bootstrapHintPresent", "factorConfigured", "passwordDigestPresent", "passwordHintPresent", "records", "tokenPresent"} {
				v := report.Retention[i]
				n := int64(1)
				if i >= 4 {
					n = 130
				}
				if v.Owner != "accounts" || v.View != "retention-accounts-auth" || v.Class != view || v.Count != n {
					t.Fatalf("unexpected report row %+v", v)
				}
			}
			normalizeReport := func(r maintenanceOutput) []byte {
				var stamped struct{ AsOf string }
				if err := json.Unmarshal(r.wire, &stamped); err != nil || r.AsOf.IsZero() {
					t.Fatal("invalid report clock")
				}
				return bytes.Replace(r.wire, []byte(`"asOf":"`+stamped.AsOf+`"`), []byte(`"asOf":"<timestamp>"`), 1)
			}
			for _, prefixes := range [][]string{{"MONGO_"}, {"", "MONGO_"}} {
				other, code := startMaintenance(t, bin, "retention", db.Reader, prefixes...).wait(t)
				if code != 0 || !bytes.Equal(normalizeReport(report), normalizeReport(other)) {
					t.Fatal("legacy or dual config changed the report")
				}
			}
			denied := call("apply", db.Reader, 1)
			if denied.Failure != "database_or_definition" || len(denied.Repairs) != 0 {
				t.Fatal("read-only identity obtained repair permission")
			}
			if s := db.observe(t, "state"); s.Counter != 0 || s.Fence != 0 {
				t.Fatal("inspection or denied apply mutated the database")
			}
			db.observe(t, "block-checkpoint")
			failed := call("apply", db.Writer, 1)
			if failed.Failure != "database_or_definition" {
				t.Fatal("failed final page was reported as successful")
			}
			first := db.observe(t, "state")
			if first.Counter != 0 || first.Fence != 1 || first.Phase != 2 || first.Status != "running" || first.Owner == "" {
				t.Fatalf("counter update escaped failed checkpoint transaction: %+v", first)
			}
			db.observe(t, "busy")
			busy := call("apply", db.Writer, 1)
			if busy.Failure != "lease_busy" {
				t.Fatal("another process acquired an unexpired lease")
			}
			db.observe(t, "allow-checkpoint")
			db.observe(t, "expire")
			// Start both actual processes before collecting either exit. A process
			// racing the takeover may see a live lease or the completed work.
			firstWriter := startMaintenance(t, bin, "apply", db.Writer, "")
			secondWriter := startMaintenance(t, bin, "apply", db.Writer, "")
			applied := 0
			for _, p := range []*maintenanceProcess{firstWriter, secondWriter} {
				result, code := p.wait(t)
				switch {
				case code == 1 && result.Failure == "lease_busy":
				case code == 0 && len(result.Repairs) == 1 && result.Repairs[0].State == "applied":
					want(result, "applied", 1, 1)
					applied++
				case code == 0:
					want(result, "clean", 0, 0)
				default:
					t.Fatalf("competing process failed with %q", result.Failure)
				}
			}
			if applied != 1 {
				t.Fatal("expected one committing repair owner")
			}
			finished := db.observe(t, "state")
			if finished.Counter != 130 || (finished.Fence < first.Fence+1 || finished.Fence > first.Fence+2) || finished.Owner == first.Owner || finished.Status != "complete" {
				t.Fatal("new operator did not resume the stored definition under a new fence")
			}
			want(call("verify", db.Reader, 0), "clean", 0, 0)
			want(call("apply", db.Writer, 0), "clean", 0, 0)
			last := db.observe(t, "state")
			if last.Counter != finished.Counter || last.Fence != finished.Fence {
				t.Fatal("replay reallocated the counter")
			}
			db.observe(t, "invalid-account")
			invalid := call("verify", db.Reader, 1)
			if len(invalid.Repairs) != 1 || invalid.Repairs[0].State != "invalid" || invalid.Repairs[0].Invalid != 1 || invalid.Repairs[0].Changed != 0 {
				t.Fatal("invalid restored UID was treated as clean")
			}
			if s := db.observe(t, "state"); s.Counter != 130 || s.Fence != finished.Fence {
				t.Fatal("verification changed the high-water mark")
			}
			db.observe(t, "replace-with-max")
			want(call("apply", db.Writer, 0), "applied", 1, 1)
			if state := db.observe(t, "state"); state.Counter != math.MaxInt64 {
				t.Fatal("repair rounded the maximum 64-bit account number")
			}
			want(call("verify", db.Reader, 0), "clean", 0, 0)

		})
	}
}
