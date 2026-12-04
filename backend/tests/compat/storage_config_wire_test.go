package compat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

// Each scenario must fail while assembling the unchanged production entry point.
// The deliberately unreachable URI makes an accidental connection observable.
func verifyConfigDiagnostic(t *testing.T, dir, binary, profile, message, owner, field string, values ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary)
	cmd.Dir = dir
	cmd.Env = append(testcheckout.RuntimeEnv(), "MONGODB_URI=mongodb://127.0.0.1:1", "MONGODB_NAME=unopened", "SERVER_TLS_MODE=proxy")
	cmd.Env = append(cmd.Env, values...)
	var capture processReport
	capture.attach(cmd)
	err := cmd.Run()
	var exit *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() != 1 || capture.stdout.Len() != 0 {
		t.Fatal("expected a configuration failure before the process opened resources")
	}
	got := normalizeCLIClock(t, capture.stderr.Bytes(), "time", capture.started)
	var want bytes.Buffer
	encoder := json.NewEncoder(&want)
	encoder.SetEscapeHTML(false)
	err = encoder.Encode(struct {
		Time    string `json:"time"`
		Level   string `json:"level"`
		Msg     string `json:"msg"`
		Profile string `json:"profile"`
		Phase   string `json:"phase"`
		Owner   string `json:"owner"`
		Field   string `json:"field"`
	}{"<timestamp>", "ERROR", message, profile, "assemble", owner, field})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want.Bytes()) {
		t.Fatalf("diagnostic must contain exactly the expected phase, owner, and field for %s", field)
	}
}

func TestMaintenanceConfigurationAliasDiagnostics(t *testing.T) {
	dir := t.TempDir()
	binary := buildCommand(t, dir, "data-maintenance")
	const owner = "system.maintenance.run"
	const legacy = "system.mongomaintenance.run"
	for _, tc := range []struct {
		name, owner, field string
		env                []string
	}{
		{"legacy-empty", legacy, "MONGO_MAINTENANCE_MODE", []string{"MONGO_MAINTENANCE_MODE="}},
		{"canonical-empty", owner, "MAINTENANCE_MODE", []string{"MAINTENANCE_MODE="}},
		{"mode-conflict", owner, "MAINTENANCE_MODE", []string{"MAINTENANCE_MODE=verify", "MONGO_MAINTENANCE_MODE=private-input"}},
		{"repair-conflict", owner, "MAINTENANCE_REPAIR", []string{"MAINTENANCE_MODE=verify", "MONGO_MAINTENANCE_MODE=verify", "MAINTENANCE_REPAIR=accounts.uid", "MONGO_MAINTENANCE_REPAIR=private-input"}},
		{"report-conflict", owner, "MAINTENANCE_REPORT", []string{"MONGO_MAINTENANCE_MODE=retention", "MAINTENANCE_REPORT=accounts", "MONGO_MAINTENANCE_REPORT=private-input"}},
		{"legacy-wrong-mode", legacy, "MONGO_MAINTENANCE_REPORT", []string{"MAINTENANCE_MODE=verify", "MONGO_MAINTENANCE_REPORT=private-input"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verifyConfigDiagnostic(t, dir, binary, "datamaintain", "maintenance failed", tc.owner, tc.field, tc.env...)
		})
	}
}

func TestAuditConfigurationRetainsOperatorDiagnostics(t *testing.T) {
	dir := t.TempDir()
	binary := buildCommand(t, dir, "server")
	names := []string{"AUDIT_DATABASE=audit", "AUDIT_READER_USER=reviewer", "AUDIT_READER_ROLE=reader"}
	path := "AUDIT_JOURNAL_PATH=" + filepath.Join(dir, "journal")
	for _, tc := range []struct {
		name, field string
		values      []string
	}{
		{"journal-only", "AUDIT_DATABASE", []string{path}},
		{"reader-missing", "AUDIT_READER_USER", []string{names[0], path}},
		{"role-missing", "AUDIT_READER_ROLE", slices.Concat(names[:2], []string{path})},
		{"path-before-retention", "AUDIT_JOURNAL_PATH", names},
		{"invalid-days", "AUDIT_RETENTION_DAYS", slices.Concat(names, []string{path, "AUDIT_RETENTION_DAYS=private-input"})},
		{"invalid-capacity", "AUDIT_JOURNAL_CAPACITY", slices.Concat(names, []string{path, "AUDIT_RETENTION_DAYS=30", "AUDIT_JOURNAL_CAPACITY=private-input"})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verifyConfigDiagnostic(t, dir, binary, "serverfull", "server stopped", "system.auditstore.sink", tc.field, tc.values...)
		})
	}
}

func TestProviderReplacementRetainsDeployedDiagnosticOwners(t *testing.T) {
	dir := t.TempDir()
	server := buildCommand(t, dir, "server")
	for _, tc := range []struct{ field, owner string }{
		{"DEPENDENCY_CFIMAGES_POLICY", "integrations.cfimages.sign"},
		{"DEPENDENCY_CFSTREAM_POLICY", "integrations.cfstream.create"},
		{"DEPENDENCY_ELASTICVIDEO_POLICY", "integrations.elasticvideo.index"},
		{"DEPENDENCY_AWSSECRETS_POLICY", "integrations.awssecrets.read"},
		{"DEPENDENCY_SMTP_POLICY", "integrations.smtp.delivery"},
		{"SECRET_RESOURCE_BINDINGS", "integrations.secret-reader.read"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			verifyConfigDiagnostic(t, dir, server, "serverfull", "server stopped", tc.owner, tc.field, tc.field+"=private-input")
		})
	}
	t.Run("worker", func(t *testing.T) {
		worker := buildCommand(t, dir, "video-index-worker")
		verifyConfigDiagnostic(t, dir, worker, "videoindexworker", "maintenance failed", "integrations.elasticvideo.index", "DEPENDENCY_ELASTICVIDEO_POLICY", "DEPENDENCY_ELASTICVIDEO_POLICY=private-input")
	})
}
