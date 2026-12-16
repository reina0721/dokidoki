package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/realtimegateway"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestMainRejectsInvalidConfiguration(t *testing.T) {
	testcheckout.RejectCommandConfig(t, main, "realtimegateway", "REALTIME_LISTEN_PORT")
}

func TestMainHealthcheckProbesRealtimeGatewayListener(t *testing.T) {
	const childEnv = "DOKIDOKI_TEST_REALTIME_HEALTHCHECK_CHILD"
	if os.Getenv(childEnv) == "1" {
		os.Args = []string{os.Args[0], "-healthcheck"}
		main()
		os.Exit(0)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(socket.Addr().(*net.TCPAddr).Port)
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("SERVER_ENV", "dev")
	t.Setenv("REALTIME_LISTEN_HOST", "127.0.0.1")
	t.Setenv("REALTIME_LISTEN_PORT", port)
	t.Setenv("REALTIME_TLS_MODE", "proxy")

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	var runErr error
	go func() {
		defer close(done)
		runErr = realtimegateway.Run(ctx, nil)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
			if runErr != nil {
				t.Errorf("realtime-gateway exit: %v", runErr)
			}
		case <-time.After(30 * time.Second):
			t.Error("realtime-gateway did not exit within shutdown budget")
		}
	})

	client := &http.Client{Transport: &http.Transport{}, Timeout: 2 * time.Second}
	defer client.CloseIdleConnections()
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, probeErr := client.Get("http://127.0.0.1:" + port + "/healthz")
		if probeErr == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("realtime-gateway did not serve /healthz in time: %v", probeErr)
		}
		time.Sleep(30 * time.Millisecond)
	}

	runHealthcheck := func(portVal string) ([]byte, error) {
		cctx, ccancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer ccancel()
		cmd := exec.CommandContext(cctx, exe, "-test.run=^"+t.Name()+"$")
		cmd.Dir = t.TempDir()
		cmd.Env = append(testcheckout.RuntimeEnv(),
			childEnv+"=1",
			"REALTIME_LISTEN_PORT="+portVal,
			"REALTIME_TLS_MODE=proxy",
		)
		return cmd.CombinedOutput()
	}

	if out, err := runHealthcheck(port); err != nil {
		t.Fatalf("expected realtime-gateway -healthcheck exit 0, got err=%v output=%s", err, out)
	}

	closedSock, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := strconv.Itoa(closedSock.Addr().(*net.TCPAddr).Port)
	_ = closedSock.Close()

	out, err := runHealthcheck(closedPort)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("expected -healthcheck exit 1 on closed port, got err=%v output=%s", err, out)
	}
	var diag map[string]any
	if unmarshalErr := json.Unmarshal(bytes.TrimSpace(out), &diag); unmarshalErr != nil || diag["error"] == nil {
		t.Fatalf("expected sanitized JSON diagnostic on failed healthcheck, got %s", out)
	}
	cancel()
}
