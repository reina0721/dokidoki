package pool

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type capture struct{ unit host.Unit }

func (c *capture) Add(u host.Unit) error { c.unit = u; return nil }

type borrowed struct{}

func (*borrowed) RoundTrip(*http.Request) (*http.Response, error) { panic("unexpected network call") }
func TestProviderClonesItsTransportAndDoesNotCloseBorrowedTransport(t *testing.T) {
	original := http.DefaultTransport.(*http.Transport)
	var first, second capture
	a, err := Register(&first, original)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Register(&second, original)
	if err != nil {
		t.Fatal(err)
	}
	if a.Transport == original || a.Transport == b.Transport || a.Timeout != 0 || b.Timeout != 0 {
		t.Fatal("transport sharing or timeout")
	}
	app, err := host.New(host.Plan{Units: []host.Unit{first.unit}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := app.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	records := app.Resources()
	if len(records) != 1 || records[0].Owner != "system.outboundhttp.client" {
		t.Fatalf("release ownership: %+v", records)
	}
	rt := new(borrowed)
	var other capture
	c, err := Register(&other, rt)
	if err != nil || c.Transport != rt || other.unit.Init != nil {
		t.Fatal("borrowed transport must not obtain a release owner", err)
	}
}

func TestRegisteredClientRejectsUntrustedCertificate(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(77),
		Subject:      pkix.Name{CommonName: "untrusted-test"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("client accepted an untrusted certificate")
	}))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.TLS = &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		MinVersion:   tls.VersionTLS12,
	}
	srv.StartTLS()
	defer srv.Close()

	var capUnit capture
	client, err := Register(&capUnit, http.DefaultTransport)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err == nil {
		resp.Body.Close()
		t.Fatal("expected TLS verification failure against untrusted self-signed server")
	}
}

func TestFallbackTimeoutAbortsTricklingBodyWhenContextHasNoDeadline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("expected http.Flusher")
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("head"))
		flusher.Flush()
		// Trickle hang after sending headers until client cancels.
		<-r.Context().Done()
	}))
	defer srv.Close()

	cfg := defaults()
	cfg.FallbackTimeout = 80 * time.Millisecond
	var capUnit capture
	client, err := RegisterWithSettings(&capUnit, http.DefaultTransport, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()

	// 1. Request with NO context deadline must abort trickling body via fallback timeout!
	reqNoDeadline, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(reqNoDeadline)
	if err != nil {
		t.Fatalf("expected initial 200 headers before body trickle timeout, got %v", err)
	}
	_, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr == nil {
		t.Fatal("expected trickling response body read to fail after fallback timeout")
	}

	// 2. Explicit longer caller deadline is respected and NOT truncated by a shorter fallback timeout.
	fastDelayed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-time.After(130 * time.Millisecond):
			_, _ = w.Write([]byte("complete"))
		case <-r.Context().Done():
		}
	}))
	defer fastDelayed.Close()

	longCtx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	reqExplicit, err := http.NewRequestWithContext(longCtx, http.MethodGet, fastDelayed.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	respExplicit, err := client.Do(reqExplicit)
	if err != nil {
		t.Fatalf("explicit deadline request failed: %v", err)
	}
	data, err := io.ReadAll(respExplicit.Body)
	_ = respExplicit.Body.Close()
	if err != nil || string(data) != "complete" {
		t.Fatalf("explicit caller deadline was truncated: data=%q err=%v", string(data), err)
	}
}
