package videoupload_test

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videoupload"
)

type reservationGate struct {
	channel string
	begin   int
	result  []bool
	reject  bool
}

func (g *reservationGate) Open(d dependency.Descriptor, _ dependency.Policy) (dependency.Gate, error) {
	g.channel = d.Purpose
	return g, nil
}
func (g *reservationGate) Begin(ctx context.Context) (context.Context, func(bool), error) {
	g.begin++
	if g.reject {
		return nil, nil, errors.New("channel unavailable")
	}
	return ctx, func(failed bool) { g.result = append(g.result, failed) }, nil
}

func reserve(t *testing.T, endpoint string, borrowed *http.Client, channels dependency.Factory) func(context.Context) (string, error) {
	t.Helper()
	creator, err := videoupload.Bind(videoupload.Inputs{Settings: videoupload.Settings{Endpoint: endpoint, Token: "fixture"}, Client: borrowed, Gates: channels})
	if err != nil {
		t.Fatal(err)
	}
	return func(ctx context.Context) (string, error) {
		session, err := creator.ForTUS(media.TUSCreation{Length: "7"})(ctx, media.UploadIntent{ReservationID: "ticket", Owner: "7", Purpose: "video-stream"})
		return session.Destination, err
	}
}

func TestReservationOriginAndSingleChannelOutcome(t *testing.T) {
	var calls, foreign, redirects atomic.Int32
	dest := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { foreign.Add(1) }))
	defer dest.Close()
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("provider missing its credential")
		}
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/complete", http.StatusFound)
		case "/cross":
			http.Redirect(w, r, dest.URL+"/private-redirect", http.StatusFound)
		case "/complete":
			w.Header().Set("Location", "https://uploads.example.test/reservation")
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer provider.Close()
	borrowed := provider.Client()
	borrowed.CheckRedirect = func(*http.Request, []*http.Request) error { redirects.Add(1); return nil }
	gate := new(reservationGate)
	const wantURL = "https://uploads.example.test/reservation"
	for _, tc := range []struct {
		path     string
		failed   bool
		attempts int32
	}{{"/same", false, 2}, {"/cross", true, 1}, {"/failed", true, 1}} {
		initial := calls.Load()
		before := gate.begin
		run := reserve(t, provider.URL+tc.path+"?private-query=1", borrowed, gate)
		result, err := run(t.Context())
		if calls.Load()-initial != tc.attempts || gate.channel != "video.upload" || gate.begin != before+1 || len(gate.result) != gate.begin || gate.result[len(gate.result)-1] != tc.failed {
			t.Fatal("wrong logical operation count", calls.Load()-initial, gate)
		}
		if tc.failed {
			if err == nil || strings.Contains(err.Error(), "private") || result != "" {
				t.Fatal("unhandled/unsafe upstream error", result, err)
			}
		} else if err != nil || result != wantURL {
			t.Fatal("valid client upload destination changed", result, err)
		}
	}
	if foreign.Load() != 0 || redirects.Load() != 1 {
		t.Fatal("redirect reached a foreign host or caller callback", foreign.Load(), redirects.Load())
	}
	before := calls.Load()
	run := reserve(t, provider.URL+"/same", borrowed, gate)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := run(ctx)
	if !errors.Is(err, context.Canceled) || gate.result[len(gate.result)-1] || calls.Load() != before {
		t.Fatal("caller cancellation counted as provider failure", err, gate)
	}
	gate.reject = true
	_, err = run(t.Context())
	if err == nil || !slices.Equal(gate.result, []bool{false, true, true, false}) || calls.Load() != before {
		t.Fatal("denied operation hit provider", err, gate)
	}
}

func TestInvalidReservationEndpointFailsOnlyOnUse(t *testing.T) {
	gate := new(reservationGate)
	run := reserve(t, "https://user:private@example.test/x", &http.Client{}, gate)
	_, err := run(t.Context())
	var field *config.FieldError
	if !errors.As(err, &field) || field.Field != "CF_STREAM_TUS_ENDPOINT_URL" || strings.Contains(err.Error(), "private") || gate.begin != 0 {
		t.Fatal("configuration error escaped or reached provider", err, gate)
	}
}
