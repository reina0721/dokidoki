package compat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
)

func TestAuditLogControlLeaseLive(t *testing.T) {
	origStdout := os.Stdout
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	var (
		bufMu sync.Mutex
		buf   bytes.Buffer
		done  = make(chan struct{})
	)
	go func() {
		defer close(done)
		tmp := make([]byte, 4096)
		for {
			n, rerr := pr.Read(tmp)
			if n > 0 {
				bufMu.Lock()
				buf.Write(tmp[:n])
				bufMu.Unlock()
			}
			if rerr != nil {
				return
			}
		}
	}()
	os.Stdout = pw
	restored := false
	restore := func() {
		if restored {
			return
		}
		restored = true
		os.Stdout = origStdout
		_ = pw.Close()
		<-done
		_ = pr.Close()
	}
	defer restore()

	settings := map[string]string{"LOG_LEVEL": "info"}
	operator, anonymous, _ := fixtures.LogControlTLS(t, settings)
	site, stop := fixtures.OpenZeroConfig(t, "dev", settings)
	defer func() {
		stop()
		restore()
	}()

	logs := func() []byte {
		bufMu.Lock()
		defer bufMu.Unlock()
		return bytes.Clone(buf.Bytes())
	}
	facts := site.AuditStore(t).Collection("audit-events")
	verifyLogControlLease(t, site, operator, anonymous, logs, facts)
}

func verifyLogControlLease(t *testing.T, site *fixtures.Server, operator, anonymous *http.Client, logs func() []byte, facts datastore.Collection) {
	t.Helper()
	readLog := func() (address string, requests int) {
		t.Helper()
		for line := range bytes.Lines(logs()) {
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) == 0 || trimmed[0] != '{' {
				continue
			}
			var event struct {
				Message string `json:"msg"`
				Address string `json:"control_address"`
			}
			if json.Unmarshal(trimmed, &event) != nil {
				t.Fatalf("unexpected application log format: %s", trimmed)
			}
			switch event.Message {
			case "log control listening":
				address = event.Address
			case "http request":
				requests++
			}
		}
		return
	}
	var addr string
	waitDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(waitDeadline) {
		addr, _ = readLog()
		if addr != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	ap, err := netip.ParseAddrPort(addr)
	if err != nil || !ap.Addr().IsLoopback() || ap.Port() == 0 || "https://"+addr == site.URL {
		t.Fatalf("private listener did not publish a separate loopback socket: %q", addr)
	}
	const lease = "/level/error?seconds=1"
	call := func(client *http.Client, method, url string) (*http.Response, error) {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), method, url, nil)
		if err != nil {
			t.Fatal("could not build test request")
		}
		r.Header.Set("X-Operator", "wire-spoofed-operator")
		res, err := client.Do(r)
		if res != nil {
			defer res.Body.Close()
			if _, err := io.Copy(io.Discard, res.Body); err != nil {
				t.Fatal("could not read full TLS response")
			}
		}
		return res, err
	}
	public, err := call(site.Client(), http.MethodPut, site.URL+lease)
	if err != nil || public.StatusCode != http.StatusNotFound {
		t.Fatal("a log control route was reachable through the public listener")
	}
	private := "https://" + addr + lease
	if res, err := call(anonymous, http.MethodPut, private); err == nil || res != nil {
		t.Fatal("private listener accepted a client without a certificate")
	}
	actions := datastore.InAny("action", "telemetry.level.error", "telemetry.level.expire")
	if n, err := facts.Count(t.Context(), actions); err != nil || n != 0 {
		t.Fatalf("a rejected control attempt created an audit decision: count=%d err=%v", n, err)
	}
	probe := func() int {
		t.Helper()
		res, err := call(site.Client(), http.MethodGet, site.URL+"/healthz")
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatal("application probe failed")
		}
		// Allow stdout pipe reader goroutine to drain written JSON line.
		deadline := time.Now().Add(500 * time.Millisecond)
		_, n := readLog()
		for time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
			_, cur := readLog()
			if cur > n {
				return cur
			}
		}
		return n
	}
	_, before := readLog()
	if got := probe(); got != before+1 {
		t.Fatalf("startup info level did not report the application request: before=%d got=%d", before, got)
	}
	response, err := call(operator, http.MethodPut, private)
	if err != nil || response.StatusCode != http.StatusNoContent || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("verified operator could not obtain the one-second lease: err=%v resp=%v", err, response)
	}
	if got := probe(); got != before+1 {
		t.Fatalf("the private lease did not suppress an ordinary info access event: before=%d got=%d", before, got)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	var expiration wireFact
	for {
		err := facts.FindOne(ctx, datastore.Eq("action", "telemetry.level.expire"), datastore.FindOneOptions{}, &expiration)
		if err == nil {
			break
		}
		if !errors.Is(err, datastore.ErrNotFound) {
			t.Fatalf("reader could not confirm lease expiration: %v", err)
		}
		select {
		case <-ctx.Done():
			t.Fatal("the issued lease did not expire")
		case <-tick.C:
		}
	}
	if got := probe(); got != before+2 {
		t.Fatalf("expiry did not restore the startup level on the application listener: before=%d got=%d", before, got)
	}
	var allowed wireFact
	err = facts.FindOne(ctx, datastore.And(datastore.Eq("action", "telemetry.level.error"), datastore.Eq("outcome", "allowed")), datastore.FindOneOptions{}, &allowed)
	if err != nil || expiration.Occurred.Before(allowed.Occurred.Add(time.Second)) {
		t.Fatalf("the recorded lease expired before its one-second duration: err=%v allowed=%v exp=%v", err, allowed.Occurred, expiration.Occurred)
	}
}

type wireFact struct {
	Occurred time.Time `store:"occurredAt" json:"occurredAt"`
}
