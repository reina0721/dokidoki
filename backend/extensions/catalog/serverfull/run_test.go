package serverfull

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
)

func TestCommandReportsOneSafeConfigurationFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("SERVER_TLS_MODE", "proxy")
	t.Setenv("MONGODB_URI", "mongodb://127.0.0.1:1")
	t.Setenv("MONGODB_NAME", "unopened")
	for _, tc := range []struct{ field, owner string }{
		{"LOG_LEVEL", "system.telemetry.logger"},
		{"VERIFICATION_MAIL_EXPIRY_COPY", "domains.verification.mail"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			t.Setenv(tc.field, "secret-diagnostic-sentinel")
			assertSingleConfigurationFailure(t, tc.owner, tc.field)
		})
	}
}

func assertSingleConfigurationFailure(t *testing.T, owner, field string) {
	t.Helper()
	var output bytes.Buffer
	if err := RunWithDiagnostics(t.Context(), &output); err == nil {
		t.Fatal("invalid configuration started the site")
	}
	if bytes.Contains(output.Bytes(), []byte("secret-diagnostic-sentinel")) {
		t.Fatal("terminal event disclosed a configuration value")
	}
	decoder := json.NewDecoder(&output)
	var record map[string]any
	if err := decoder.Decode(&record); err != nil || record["msg"] != "server stopped" || record["phase"] != "assemble" || record["owner"] != owner || record["field"] != field {
		t.Fatal("missing safe location in terminal event", err)
	}
	if err := decoder.Decode(&record); err != io.EOF {
		t.Fatal("more than one terminal event", err)
	}
}

type unprintableFailure struct{}

func (unprintableFailure) Error() string { panic("terminal reporting formatted an opaque error") }

func TestTerminalReportDoesNotFormatExternalFailures(t *testing.T) {
	var output bytes.Buffer
	reportFailure(&output, "start", unprintableFailure{})
	var record map[string]any
	if err := json.Unmarshal(output.Bytes(), &record); err != nil || record["phase"] != "start" || record["error"] != nil {
		t.Fatal("unsafe terminal report", err)
	}
}

func TestFullStartupUsesConfiguredPreparationWindow(t *testing.T) {
	for _, tc := range []struct {
		setting string
		want    time.Duration
	}{{"", 39 * time.Second}, {"600ms", 16800 * time.Millisecond}, {time.Duration(math.MaxInt64 / 3).String(), time.Duration(math.MaxInt64)}} {
		plan, err := assemble.Build(t.Context(), Catalog(), func(context.Context, []string) (map[string]string, error) {
			return map[string]string{"MONGODB_URI": "mongodb://127.0.0.1:1", "MONGODB_NAME": "test", "MONGODB_TIMEOUT": tc.setting, "SERVER_TLS_MODE": "proxy"}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := startupTimeout(plan); got != tc.want {
			t.Errorf("MONGODB_TIMEOUT=%q gave startup window %v, want %v", tc.setting, got, tc.want)
		}
	}
}
