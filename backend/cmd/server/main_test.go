package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
)

// The server command must build and test without the tests/ tree (see tests/archcold
// TestWholesaleHTTPRemoval), so these child-process helpers stay local to this package.

func childRuntimeEnv() []string {
	// A nil Cmd.Env would silently inherit the entire parent environment.
	env := []string{}
	for _, k := range []string{"PATH", "SystemRoot", "WINDIR", "PATHEXT", "COMSPEC", "TMP", "TEMP", "TMPDIR"} {
		if value, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+value)
		}
	}
	return env
}

func TestMainRejectsInvalidConfiguration(t *testing.T) {
	const (
		child   = "DOKIDOKI_TEST_COMMAND_CHILD"
		profile = "serverfull"
		field   = "SERVER_PORT"
		marker  = "private-invalid-setting-for-test"
	)
	if os.Getenv(child) == profile {
		main()
		t.Fatal("command accepted invalid configuration")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^"+t.Name()+"$")
	cmd.Dir = t.TempDir()
	cmd.Env = append(childRuntimeEnv(), child+"="+profile, "SERVER_ENV=dev", "DATABASE_NAME=command_fixture", "DATABASE_URI=mongodb://127.0.0.1:1", field+"="+marker)
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || ctx.Err() != nil {
		t.Fatalf("unexpected command termination: %v", err)
	}
	var diag struct{ Profile, Field, Phase string }
	if json.Unmarshal(bytes.TrimSpace(output), &diag) != nil || diag.Profile != profile || diag.Field != field || diag.Phase != "assemble" || bytes.Contains(output, []byte(marker)) {
		t.Fatal("expected a single sanitized assembly diagnostic identifying the selected profile and owner field")
	}
}

func TestMainHealthcheckFlagExitsZeroOn200AndOneOnFailure(t *testing.T) {
	const childEnv = "DOKIDOKI_TEST_SERVER_HEALTHCHECK_CHILD"
	if os.Getenv(childEnv) == "1" {
		os.Args = []string{os.Args[0], "-healthcheck"}
		main()
		os.Exit(0)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	var statusCode atomic.Int32
	statusCode.Store(http.StatusOK)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(int(statusCode.Load()))
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()

	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	runHealthcheck := func(portVal string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, "-test.run=^"+t.Name()+"$")
		cmd.Dir = t.TempDir()
		cmd.Env = append(childRuntimeEnv(),
			childEnv+"=1",
			"SERVER_PORT="+portVal,
			"SERVER_TLS_MODE=proxy",
		)
		return cmd.CombinedOutput()
	}

	if out, err := runHealthcheck(port); err != nil {
		t.Fatalf("expected -healthcheck exit 0 on healthy server, got err=%v output=%s", err, out)
	}

	statusCode.Store(http.StatusServiceUnavailable)
	out, err := runHealthcheck(port)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("expected -healthcheck exit 1 on 503, got err=%v output=%s", err, out)
	}
	var diag map[string]any
	if unmarshalErr := json.Unmarshal(bytes.TrimSpace(out), &diag); unmarshalErr != nil || diag["error"] == nil {
		t.Fatalf("expected sanitized JSON diagnostic on failed healthcheck, got %s", out)
	}
}

func TestRunServesProbesAndStopsOnCancel(t *testing.T) {
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := socket.Addr().(*net.TCPAddr)
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("SERVER_HOST", "127.0.0.1")
	t.Setenv("SERVER_PORT", strconv.Itoa(address.Port))
	t.Setenv("SERVER_ENV", "dev")
	t.Setenv("SERVER_TLS_MODE", "proxy")

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	var runErr error
	go func() {
		defer close(done)
		runErr = serverfull.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
			if runErr != nil {
				t.Errorf("server exit: %v", runErr)
			}
		case <-time.After(30 * time.Second):
			t.Error("server did not exit within the shutdown budget")
		}
	})

	client := &http.Client{Transport: &http.Transport{}, Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	base := "http://" + address.String()
	startup := time.NewTimer(90 * time.Second)
	defer startup.Stop()
	retry := time.NewTicker(50 * time.Millisecond)
	defer retry.Stop()
	var health *http.Response
	for {
		health, err = client.Get(base + "/healthz")
		if err == nil {
			break
		}
		select {
		case <-done:
			t.Fatalf("server exited before responding to health check: %v", runErr)
		case <-startup.C:
			t.Fatalf("server did not respond to health check: %v", err)
		case <-retry.C:
		}
	}
	checkProbe(t, health, `{"status":"ok"}`)

	ready, err := client.Get(base + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	checkProbe(t, ready, `{"status":"ready"}`)
	if policy := ready.Header.Get("Cache-Control"); policy != "no-store" {
		t.Errorf("readiness Cache-Control = %q, want no-store", policy)
	}
	cancel()
}

func checkProbe(t *testing.T, response *http.Response, wantBody string) {
	t.Helper()
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || string(body) != wantBody {
		t.Errorf("probe %s returned %d %q, want 200 %q", response.Request.URL.Path, response.StatusCode, body, wantBody)
	}
	if contentType := response.Header.Get("Content-Type"); contentType != "application/json" {
		t.Errorf("probe %s Content-Type = %q, want application/json", response.Request.URL.Path, contentType)
	}
}
