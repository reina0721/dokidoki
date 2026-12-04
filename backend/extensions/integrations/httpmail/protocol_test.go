package httpmail

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mail"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestHTTPMailRequiresExplicitReceiptAndNeverReplays(t *testing.T) {
	var requests atomic.Int32
	entered := make(chan struct{})
	disconnected := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, e := io.Copy(io.Discard, r.Body)
		if e != nil {
			t.Error(e)
			return
		}
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/unexpected", 307)
		case "/missing":
			w.WriteHeader(202)
			io.WriteString(w, `{"state":"queued"}`)
		case "/lost":
			close(entered)
			<-r.Context().Done()
			close(disconnected)
		default:
			t.Error("replayed mail")
		}
	}))
	defer srv.Close()
	msg := mail.RenderedMessage{Recipient: "to@example.test", Subject: "test", HTML: "body"}
	bind := func(path string) mail.Deliverer {
		t.Helper()
		s, e := Bind(Inputs{Settings: Settings{Endpoint: srv.URL + path, Token: "key", From: "from@example.test"}, Client: srv.Client()})
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	canceled, stop := context.WithCancel(t.Context())
	stop()
	if o, e := bind("/lost").Deliver(canceled, msg); o != mail.PreSend || !errors.Is(e, context.Canceled) {
		t.Fatal(o, e)
	}
	invalid := msg
	invalid.Recipient = "bad\r\ninjected"
	if o, e := bind("/lost").Deliver(t.Context(), invalid); o != mail.PreSend || e == nil || requests.Load() != 0 {
		t.Fatal(o, e, requests.Load())
	}
	for _, path := range []string{"/redirect", "/missing"} {
		if o, e := bind(path).Deliver(t.Context(), msg); o != mail.Unknown || e == nil {
			t.Fatal(path, o, e)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	s := bind("/lost")
	go func() {
		defer close(done)
		o, e := s.Deliver(ctx, msg)
		if o != mail.Unknown || !errors.Is(e, context.Canceled) {
			t.Error(o, e)
		}
	}()
	<-entered
	cancel()
	<-done
	<-disconnected
	if n := requests.Load(); n != 3 {
		t.Fatal("one submission per admitted letter", n)
	}
}
