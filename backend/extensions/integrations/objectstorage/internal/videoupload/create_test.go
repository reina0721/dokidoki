package videoupload

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/api"
)

func TestUploadRejectsMissingOrNonPositiveByteCount(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer provider.Close()
	adapter := New(Settings{Endpoint: provider.URL + "/tus", Token: "stream"}, provider.Client())
	zero := int64(0)
	neg := int64(-5)
	for _, bc := range []*int64{nil, &zero, &neg} {
		grant, err := adapter.Reserve(t.Context(), api.VideoUploadRequest{ByteCount: bc})
		if !errors.Is(err, ErrInvalidByteCount) || grant.Destination != "" {
			t.Fatalf("expected ErrInvalidByteCount for %v, got grant=%+v err=%v", bc, grant, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("invalid byte counts must not hit upstream, got %d calls", calls.Load())
	}
}

func TestUploadRequestContracts(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("account") != "local" || r.Method != "POST" || r.TLS == nil {
			t.Error(r.Method, r.URL)
		}
		if r.Header.Get("Upload-Length") != "1024" || r.Header.Get("Upload-Metadata") != "" || r.Header.Get("Tus-Resumable") != "1.0.0" || r.Header.Get("Authorization") != "Bearer stream" || r.ContentLength != 0 {
			t.Errorf("TUS headers %v, length %d", r.Header, r.ContentLength)
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer provider.Close()
	adapter := New(Settings{Endpoint: provider.URL + "/tus?account=local", Token: "stream"}, provider.Client())
	if location, err := adapter.create(t.Context(), "1024", ""); err == nil || location != "" {
		t.Fatal("accepted failed upstream response")
	}
	if calls.Load() != 1 {
		t.Fatalf("upload reservations sent %d times", calls.Load())
	}
}

func TestUploadConfigurationErrors(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("sent an upload reservation without an injected client")
	}))
	defer provider.Close()
	for _, tc := range []struct{ name, endpoint, token, want string }{
		{"missing endpoint", "", "token", "stream configuration is incomplete"},
		{"missing token", provider.URL, "", "stream configuration is incomplete"},
		{"missing client", provider.URL, "token", "upload HTTP client is not configured"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adapter := New(Settings{Endpoint: tc.endpoint, Token: tc.token}, nil)
			if location, err := adapter.create(t.Context(), "1024", ""); err == nil || err.Error() != tc.want || location != "" {
				t.Errorf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSlowReservationSeesCancellation(t *testing.T) {
	for _, mode := range []string{"cancel", "deadline"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			entered := make(chan struct{})
			peerStopped := make(chan struct{})
			deadline := time.Now().Add(10 * time.Second)
			peer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) != 1 {
					t.Error("reservation retried")
					return
				}

				close(entered)
				select {
				case <-r.Context().Done():
					close(peerStopped)
				case <-time.After(time.Until(deadline)):
					t.Error("upstream did not observe cancellation")
				}
			}))
			defer peer.Close()
			adapter := New(Settings{Endpoint: peer.URL, Token: "token"}, peer.Client())
			ctx, cancel := context.WithCancel(t.Context())
			want := context.Canceled
			if mode == "deadline" {
				cancel()
				ctx, cancel = context.WithTimeout(t.Context(), 650*time.Millisecond)
				want = context.DeadlineExceeded
			}
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := adapter.create(ctx, "1024", ""); done <- err }()
			select {
			case <-entered:
			case <-time.After(time.Until(deadline)):
				t.Fatal("request never reached upstream")
			}
			if mode == "cancel" {
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, want) {
					t.Fatalf("got %v; want %v", err, want)
				}
			case <-time.After(time.Until(deadline)):
				t.Fatal("request never completed")
			}
			select {
			case <-peerStopped:
			case <-time.After(time.Until(deadline)):
				t.Fatal("cancellation never reached peer")
			}
			if calls.Load() != 1 {
				t.Fatal("reservation count", calls.Load())
			}
		})
	}
}
