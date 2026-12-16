package assemble

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

func TestMissingUnitReportUsesOnlyDeclaredSelection(t *testing.T) {
	c := Catalog{Profile: spi.Profile{ID: "isolated", Selected: []string{"exists", "gone.http", "gone.setup", "untrusted:\nvalue"}}, Manifests: []spi.Manifest{{Units: []spi.Declaration{{ID: "exists"}}}}, Diagnostics: []string{"untrusted free-form diagnostic"}}
	_, err := Build(t.Context(), c, nil)
	if err == nil || !slices.Equal(MissingSelectedUnits(err), []string{"gone.http", "gone.setup"}) {
		t.Fatal("missing static IDs were lost or unsafe data was returned")
	}
	ids := MissingSelectedUnits(err)
	ids[0] = "changed"
	if MissingSelectedUnits(err)[0] != "gone.http" {
		t.Fatal("failure allowed a caller to overwrite its diagnostics")
	}
}

func TestSanitizeErrorTextRedactsCredentialsWhilePreservingReason(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		mustHave []string
		mustOmit []string
	}{
		{
			name:     "URI userinfo with password",
			raw:      "dial postgres://admin:Sup3rS3cret!@10.20.30.40:5432/dokidoki: connect: connection refused",
			mustHave: []string{"postgres://[REDACTED]@10.20.30.40:5432/dokidoki", "connection refused"},
			mustOmit: []string{"Sup3rS3cret", "admin:"},
		},
		{
			name:     "MySQL DSN userinfo",
			raw:      "open root:my-db-pass@tcp(127.0.0.1:3306)/app: access denied",
			mustHave: []string{"[REDACTED]@tcp(127.0.0.1:3306)/app", "access denied"},
			mustOmit: []string{"my-db-pass", "root:"},
		},
		{
			name:     "secret query parameters and bearer token",
			raw:      "webhook failed: url=https://hooks.internal/cb?api_key=tok_live_999&mode=sync Authorization: Bearer eyJhbGciOiJIUzI1NiJ9",
			mustHave: []string{"api_key=[REDACTED]", "mode=sync", "[REDACTED]"},
			mustOmit: []string{"tok_live_999", "eyJhbGciOiJIUzI1NiJ9"},
		},
		{
			name:     "capability version suffix preserved",
			raw:      "consumer kit.task requires kit.input@1",
			mustHave: []string{"consumer kit.task requires kit.input@1"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeErrorText(tc.raw)
			for _, want := range tc.mustHave {
				if !strings.Contains(got, want) {
					t.Errorf("SanitizeErrorText(%q) = %q, missing %q", tc.raw, got, want)
				}
			}
			for _, secret := range tc.mustOmit {
				if strings.Contains(got, secret) {
					t.Errorf("SanitizeErrorText(%q) = %q, leaked %q", tc.raw, got, secret)
				}
			}
		})
	}
}

func TestDiagnosticSinkEnrichesSingleJSONObjectAndSanitizesSecrets(t *testing.T) {
	cat := Catalog{Profile: spi.Profile{ID: "serverfull"}}
	var stderr bytes.Buffer
	sink, flush := cat.DiagnosticSink(&stderr)

	_, _ = sink.Write([]byte(`{"time":"2026-01-01T00:00:00Z","level":"ERROR","msg":"server stopped","profile":"serverfull","phase":"start"}` + "\n"))
	flush(errors.New("listen HTTP 0.0.0.0:443: permission denied (upstream redis://:topsecret@10.0.0.2:6379)"))

	raw := stderr.Bytes()
	if bytes.Contains(raw, []byte("topsecret")) {
		t.Fatalf("diagnostic sink leaked credential: %s", raw)
	}
	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(raw), &record); err != nil {
		t.Fatalf("expected single valid JSON object, got %q: %v", raw, err)
	}
	errField, _ := record["error"].(string)
	if !strings.Contains(errField, "permission denied") || !strings.Contains(errField, "redis://[REDACTED]@10.0.0.2:6379") {
		t.Fatalf("expected sanitized error detail in JSON record, got %q", errField)
	}
}

func TestProbeLocalHealthHTTPAndDirectTLS(t *testing.T) {
	healthy := true
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/healthz" || !healthy {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	t.Run("proxy HTTP mode", func(t *testing.T) {
		healthy = true
		srv := httptest.NewServer(handler)
		defer srv.Close()
		_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}

		cat := Catalog{
			Profile: spi.Profile{ID: "serverfull", Selected: []string{"system.http.accept"}},
			Source: func(context.Context, []string) (map[string]string, error) {
				return map[string]string{"SERVER_PORT": port, "SERVER_TLS_MODE": "proxy"}, nil
			},
		}
		if err := cat.ProbeLocalHealth(t.Context()); err != nil {
			t.Fatalf("expected healthy HTTP probe, got %v", err)
		}

		healthy = false
		if err := cat.ProbeLocalHealth(t.Context()); err == nil || !strings.Contains(err.Error(), "503") {
			t.Fatalf("expected 503 failure, got %v", err)
		}
	})

	t.Run("direct TLS self-signed localhost mode", func(t *testing.T) {
		healthy = true
		srv := httptest.NewTLSServer(handler)
		defer srv.Close()
		_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}

		cat := Catalog{
			Profile: spi.Profile{ID: "serverfull", Selected: []string{"system.http.accept"}},
			Source: func(context.Context, []string) (map[string]string, error) {
				return map[string]string{"SERVER_PORT": port, "SERVER_TLS_MODE": "direct"}, nil
			},
		}
		if err := cat.ProbeLocalHealth(t.Context()); err != nil {
			t.Fatalf("expected healthy HTTPS direct-TLS probe, got %v", err)
		}
	})

	t.Run("realtime-gateway stream port resolution", func(t *testing.T) {
		healthy = true
		srv := httptest.NewServer(handler)
		defer srv.Close()
		_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}

		cat := Catalog{
			Profile: spi.Profile{ID: "realtimegateway", Selected: []string{"system.http.stream"}},
			Source: func(context.Context, []string) (map[string]string, error) {
				return map[string]string{"REALTIME_LISTEN_PORT": port, "REALTIME_TLS_MODE": "proxy"}, nil
			},
		}
		if !cat.IsHealthcheckArgs([]string{"-healthcheck"}) || !cat.IsHealthcheckArgs([]string{"--healthcheck"}) {
			t.Fatal("expected -healthcheck/--healthcheck to be recognized")
		}
		if cat.IsHealthcheckArgs([]string{"-test.run=TestMain"}) || cat.IsHealthcheckArgs(nil) {
			t.Fatal("unexpected healthcheck match on non-healthcheck args")
		}
		if err := cat.ProbeLocalHealth(t.Context()); err != nil {
			t.Fatalf("expected healthy realtime-gateway probe, got %v", err)
		}
	})

	t.Run("listener-less worker never dials and succeeds once configuration loads", func(t *testing.T) {
		// Negative control: an occupied-then-closed port proves a listener profile would fail here.
		closed, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		_, deadPort, err := net.SplitHostPort(closed.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		if err := closed.Close(); err != nil {
			t.Fatal(err)
		}
		values := map[string]string{"SERVER_PORT": deadPort, "SERVER_TLS_MODE": "proxy"}
		source := func(context.Context, []string) (map[string]string, error) { return values, nil }

		listener := Catalog{Profile: spi.Profile{ID: "serverfull", Selected: []string{"system.http.accept"}}, Source: source}
		if err := listener.ProbeLocalHealth(t.Context()); err == nil {
			t.Fatal("negative control: a listener profile must fail against a closed port")
		}
		for _, id := range []string{"asyncworker", "mediaworker", "systemupdater", "ops"} {
			worker := Catalog{Profile: spi.Profile{ID: id, Selected: []string{"system.jobs.worker"}}, Source: source}
			if err := worker.ProbeLocalHealth(t.Context()); err != nil {
				t.Fatalf("%s: listener-less probe must succeed without dialing, got %v", id, err)
			}
		}
		broken := Catalog{
			Profile: spi.Profile{ID: "asyncworker", Selected: []string{"system.jobs.worker"}},
			Source: func(context.Context, []string) (map[string]string, error) {
				return nil, errors.New("config source unavailable")
			},
		}
		if err := broken.ProbeLocalHealth(t.Context()); err == nil {
			t.Fatal("listener-less probe must still fail when configuration cannot load")
		}
	})
}
