// Package siteprocess drives a compiled HTTP release over its public socket.
// Its callers supply the database configuration and own their test data.
package siteprocess

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

// Start launches a release with a fresh TLS identity and waits for readiness.
// On hosts supporting process signals cleanup verifies that main drains and exits.
func Start(t *testing.T, binary, dir string, settings []string) (*http.Client, string) {
	t.Helper()
	client, url, _ := StartWithReadiness(t, binary, dir, settings, http.StatusOK)
	return client, url
}

// StartWithReadiness waits for the specified public readiness status. Stop
// drains the process once and can be used before reopening the same database.
func StartWithReadiness(t *testing.T, binary, dir string, settings []string, status int) (*http.Client, string, func()) {
	t.Helper()
	p := StartControlled(t, binary, dir, settings, status)
	return p.Client, p.URL, p.Stop
}

type Process struct {
	Client     *http.Client
	URL        string
	Stop, Kill func()
}

// StartControlled also supports abrupt exit at a protocol barrier, without
// treating the expected signal as a graceful-shutdown failure.
func StartControlled(t *testing.T, binary, dir string, settings []string, status int) Process {
	t.Helper()
	return StartWithDiagnostics(t, binary, dir, settings, status, nil)
}

// StartWithDiagnostics captures an explicitly enabled runtime diagnostic from the child.
func StartWithDiagnostics(t *testing.T, binary, dir string, settings []string, status int, stderr io.Writer) Process {
	t.Helper()
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := socket.Addr().(*net.TCPAddr)
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	cert, key, roots := Certificate(t)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		MinVersion: tls.VersionTLS12, RootCAs: roots,
	}}, Timeout: 3 * time.Second}
	url := "https://" + address.String()
	cmd := exec.Command(binary)
	cmd.Dir = dir
	cmd.Stderr = stderr
	cmd.Env = append(testcheckout.RuntimeEnv(), settings...)
	cmd.Env = append(cmd.Env, "SERVER_ENV=dev", "SERVER_HOST=127.0.0.1", "SERVER_PORT="+strconv.Itoa(address.Port),
		"SERVER_TLS_MODE=direct", "SSL_CERT="+cert, "SSL_KEY="+key, "LOG_LEVEL=error")
	testcheckout.ConfigureInterrupt(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		close(done)
	}()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			client.CloseIdleConnections()
			if err := testcheckout.Interrupt(cmd); err != nil {
				select {
				case <-done:
				default:
					t.Errorf("interrupt HTTP release: %v", err)
					_ = cmd.Process.Kill()
				}
			}
			select {
			case <-done:
				if waitErr != nil {
					t.Errorf("HTTP release exit: %v", waitErr)
				}
			case <-time.After(30 * time.Second):
				_ = cmd.Process.Kill()
				<-done
				t.Error("HTTP release did not drain within 30 seconds")
			}
		})
	}
	kill := func() {
		once.Do(func() {
			if err := cmd.Process.Kill(); err != nil {
				t.Error(err)
			}
			<-done
			client.CloseIdleConnections()
		})
	}

	t.Cleanup(stop)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/readyz", nil)
		if err != nil {
			t.Fatal(err)
		}
		if response, err := client.Do(req); err == nil {
			response.Body.Close()
			if response.StatusCode == status {
				return Process{Client: client, URL: url, Stop: stop, Kill: kill}
			}
		}
		select {
		case <-done:
			t.Fatalf("HTTP release exited before ready: %v", waitErr)
		case <-ctx.Done():
			t.Fatalf("HTTP release did not become ready: %v", ctx.Err())
		case <-ticker.C:
		}
	}
}
