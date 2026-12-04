package compat_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func buildCommand(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	build := exec.CommandContext(t.Context(), "go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-o", path, "./cmd/"+name)
	build.Dir = filepath.Join("..", "..")
	build.Env = testcheckout.BuildEnv()
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", name, err, output)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		t.Fatal(err)
	}
	t.Logf("release binary %s sha256=%x", name, hash.Sum(nil))
	return path
}

type processReport struct {
	stdout, stderr bytes.Buffer
	started        time.Time
}

func (r *processReport) attach(cmd *exec.Cmd) {
	r.started = time.Now()
	cmd.Stdout, cmd.Stderr = &r.stdout, &r.stderr
}

func (r *processReport) check(t *testing.T, scenario string, err error, private ...string) {
	t.Helper()
	exitCode := 0
	if err != nil {
		var status *exec.ExitError
		if !errors.As(err, &status) {
			t.Fatalf("%s: subprocess failed to execute: %v", scenario, err)
		}
		exitCode = status.ExitCode()
	}
	for _, value := range private {
		if bytes.Contains(r.stdout.Bytes(), []byte(value)) || bytes.Contains(r.stderr.Bytes(), []byte(value)) {
			t.Fatalf("%s: subprocess disclosed private fixture data", scenario)
		}
	}
	out, diag := r.stdout.Bytes(), r.stderr.Bytes()
	if len(diag) > 0 {
		diag = normalizeCLIClock(t, diag, "time", r.started)
	}
	if scenario == "maintenance-retention" || scenario == "maintenance-retention-incomplete-views" {
		out = normalizeCLIClock(t, out, "asOf", r.started)
	}
	command, name, ok := strings.Cut(scenario, "-")
	if !ok {
		t.Fatalf("invalid CLI sample name %q", scenario)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "cli", command+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var samples map[string]struct {
		ExitCode        int
		WindowsExitCode *int
		Stdout, Stderr  json.RawMessage
	}
	if err := json.Unmarshal(data, &samples); err != nil {
		t.Fatal(err)
	}
	want, ok := samples[name]
	if !ok {
		t.Fatalf("missing CLI sample %q", scenario)
	}
	wantExit := want.ExitCode
	if runtime.GOOS == "windows" && want.WindowsExitCode != nil {
		wantExit = *want.WindowsExitCode
	}
	if exitCode != wantExit {
		t.Fatalf("%s: exit %d, want %d", scenario, exitCode, wantExit)
	}
	matchCLIStream(t, scenario, "stdout", out, want.Stdout)
	matchCLIStream(t, scenario, "stderr", diag, want.Stderr)
}

// Fixture objects retain the original key order. Indentation in the archive
// is for reviewers. The executable must emit the compact object and one LF.
func matchCLIStream(t *testing.T, scenario, stream string, got []byte, archived json.RawMessage) {
	t.Helper()
	var wire bytes.Buffer
	if len(archived) > 0 {
		if err := json.Compact(&wire, archived); err != nil {
			t.Fatal(err)
		}
		wire.WriteByte('\n')
	}
	want := wire.Bytes()
	if !bytes.Equal(got, want) {
		at := 0
		for at < len(got) && at < len(want) && got[at] == want[at] {
			at++
		}
		t.Fatalf("%s %s differs at byte %d (got %d bytes, want %d)", scenario, stream, at, len(got), len(want))
	}
}

func normalizeCLIClock(t *testing.T, line []byte, field string, started time.Time) []byte {
	t.Helper()
	var record map[string]json.RawMessage
	if err := json.Unmarshal(line, &record); err != nil {
		t.Fatalf("invalid JSON containing clock field %s", field)
	}
	var stamp string
	if err := json.Unmarshal(record[field], &stamp); err != nil {
		t.Fatalf("invalid clock field %s", field)
	}
	if ts, err := time.Parse(time.RFC3339Nano, stamp); err != nil || ts.Before(started.Add(-time.Second)) || ts.After(time.Now().Add(time.Second)) {
		t.Fatalf("invalid timestamp in %s", field)
	}
	prefix := []byte(`"` + field + `":`)
	return bytes.Replace(line, append(prefix, record[field]...), []byte(`"`+field+`":"<timestamp>"`), 1)
}
