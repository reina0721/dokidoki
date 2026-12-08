package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverlite"
)

func TestRunLiteServesProbesAndStopsOnCancel(t *testing.T) {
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
		runErr = serverlite.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
			if runErr != nil {
				t.Errorf("server-lite exit: %v", runErr)
			}
		case <-time.After(30 * time.Second):
			t.Error("server-lite did not exit within the shutdown budget")
		}
	})

	client := &http.Client{Transport: &http.Transport{}, Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	base := "http://" + address.String()
	startup := time.NewTimer(45 * time.Second)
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
			t.Fatalf("server-lite exited before responding to health check: %v", runErr)
		case <-startup.C:
			t.Fatalf("server-lite did not respond to health check: %v", err)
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
