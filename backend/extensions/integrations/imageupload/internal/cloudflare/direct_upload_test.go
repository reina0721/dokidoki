package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestUploadRequestContracts(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("account") != "local" || r.Method != "POST" || r.TLS == nil {
			t.Error(r.Method, r.URL)
		}

		if err := r.ParseMultipartForm(1024); err != nil {
			t.Error(err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		expiry, err := time.Parse(time.RFC3339, r.FormValue("expiry"))
		if remaining := time.Until(expiry); err != nil || remaining < 658*time.Second || remaining > 660*time.Second || r.Header.Get("Authorization") != "Bearer images" {
			t.Error("image credentials or expiry")
		}
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, `{"success":false,"result":{"uploadURL":"https://upload.example/ignored"}}`)
	}))
	defer provider.Close()
	adapter := New(Settings{Endpoint: provider.URL + "/images?account=local", Token: "images"}, provider.Client())
	if url, err := adapter.IssueImage(t.Context(), media.ImageTicket{AssetName: "cover-7", ExpiresAt: time.Now().Add(660 * time.Second)}); err == nil || url != "" {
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
		{"missing endpoint", "", "token", "Images configuration is incomplete"},
		{"missing token", provider.URL, "", "Images configuration is incomplete"},
		{"missing client", provider.URL, "token", "upload HTTP client is not configured"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adapter := New(Settings{Endpoint: tc.endpoint, Token: tc.token}, nil)
			if url, err := adapter.IssueImage(t.Context(), media.ImageTicket{AssetName: "cover-7", ExpiresAt: time.Now().Add(660 * time.Second)}); err == nil || err.Error() != tc.want || url != "" {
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
				if err := r.ParseMultipartForm(2048); err != nil {
					t.Error(err)
					return
				}
				defer r.MultipartForm.RemoveAll()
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
			go func() { _, err := adapter.IssueImage(ctx, media.ImageTicket{AssetName: "cover-7"}); done <- err }()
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
