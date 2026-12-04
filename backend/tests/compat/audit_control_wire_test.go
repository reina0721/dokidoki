package compat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func verifyLogControlLease(t *testing.T, site *fixtures.Server, operator, anonymous *http.Client, logs func() []byte, facts *mongo.Collection) {
	t.Helper()
	readLog := func() (address string, requests int) {
		t.Helper()
		for line := range bytes.Lines(logs()) {
			var event struct {
				Message string `json:"msg"`
				Address string `json:"control_address"`
			}
			if json.Unmarshal(line, &event) != nil {
				t.Fatal("unexpected application log format")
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
	addr, _ := readLog()
	ap, err := netip.ParseAddrPort(addr)
	if err != nil || !ap.Addr().IsLoopback() || ap.Port() == 0 || "https://"+addr == site.URL {
		t.Fatal("private listener did not publish a separate loopback socket")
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
	actions := bson.M{"action": bson.M{"$in": bson.A{"telemetry.level.error", "telemetry.level.expire"}}}
	if n, err := facts.CountDocuments(t.Context(), actions); err != nil || n != 0 {
		t.Fatal("a rejected control attempt created an audit decision")
	}
	probe := func() int {
		t.Helper()
		res, err := call(site.Client(), http.MethodGet, site.URL+"/healthz")
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatal("application probe failed")
		}
		_, n := readLog()
		return n
	}
	_, before := readLog()
	if got := probe(); got != before+1 {
		t.Fatal("startup info level did not report the application request")
	}
	response, err := call(operator, http.MethodPut, private)
	if err != nil || response.StatusCode != http.StatusNoContent || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("verified operator could not obtain the one-second lease")
	}
	if got := probe(); got != before+1 {
		t.Fatal("the private lease did not suppress an ordinary info access event")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	var expiration wireFact
	for {
		err := facts.FindOne(ctx, bson.M{"action": "telemetry.level.expire"}).Decode(&expiration)
		if err == nil {
			break
		}
		if err != mongo.ErrNoDocuments {
			t.Fatal("reader could not confirm lease expiration")
		}
		select {
		case <-ctx.Done():
			t.Fatal("the issued lease did not expire")
		case <-tick.C:
		}
	}
	if got := probe(); got != before+2 {
		t.Fatal("expiry did not restore the startup level on the application listener")
	}
	var allowed wireFact
	if err := facts.FindOne(ctx, bson.M{"action": "telemetry.level.error", "outcome": "allowed"}).Decode(&allowed); err != nil || expiration.Occurred.Before(allowed.Occurred.Add(time.Second)) {
		t.Fatal("the recorded lease expired before its one-second duration")
	}
}

type wireFact struct {
	Occurred time.Time `bson:"occurredAt"`
}
