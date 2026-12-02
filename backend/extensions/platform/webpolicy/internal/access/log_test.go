package access

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	recovery "github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/recover"
)

type testObserver struct{ telemetry.Observer }

func TestDegradedCompletionRetainsWireAndContextPriority(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		ctx    context.Context
		status int
		want   string
		fail   bool
	}{
		{t.Context(), 200, "degraded", false},
		{t.Context(), 299, "degraded", false},
		{t.Context(), 302, "completed", false},
		{t.Context(), 403, "client_error", true},
		{t.Context(), 503, "server_error", true},
		{t.Context(), 504, "timeout", true},
		{canceled, 200, "canceled", true},
	} {
		result, err := classify(tc.ctx, transport.Degraded, tc.status)
		if result != tc.want || (err != nil) != tc.fail {
			t.Fatalf("status %d returned %s, want %s", tc.status, result, tc.want)
		}
	}
}

func (testObserver) Extract(ctx context.Context, _, _ string) context.Context { return ctx }
func (testObserver) Start(ctx context.Context, _ string) (context.Context, func(error)) {
	return ctx, func(error) {}
}
func (testObserver) Active(context.Context, string, int64)    {}
func (testObserver) Record(context.Context, telemetry.Sample) {}

type tracker struct{ calls, active int }

func (t *tracker) Track(http.ResponseWriter, context.Context) func() {
	t.calls++
	t.active++
	return func() { t.active-- }
}

func TestJSONObservationScopeEndsOnPanicAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		observer telemetry.Observer
		panic    bool
		want     int
	}{{"no-observer", nil, false, 0}, {"canceled", testObserver{}, false, 1}, {"panic", testObserver{}, true, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			tracked := new(tracker)
			h := Observe(slog.New(slog.DiscardHandler), tc.observer, tracked)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tracked.active != tc.want || r.Context().Err() == nil {
					t.Fatal("unexpected active request or lost cancellation")
				}
				if tc.panic {
					panic("fixture")
				}
			}))
			func() {
				defer func() {
					if (recover() != nil) != tc.panic {
						t.Error("observer changed panic behavior")
					}
				}()
				h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "GET", "/", nil))
			}()
			if tracked.calls != tc.want || tracked.active != 0 {
				t.Fatal("request was retained or tracked without observation")
			}
		})
	}
}

func TestPanicAndAccessLog(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	h := AccessLog(logger)(recovery.Recover(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("private-panic-value") })))
	r := httptest.NewRequest("POST", "/route?key=private-token", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 || w.Body.String() != "Internal Server Error\n" || strings.Contains(output.String(), "private") || !strings.Contains(output.String(), `"status":500`) {
		t.Fatal(w.Code, w.Body, output.String())
	}
}

func TestAccessLogPreservesResponseWriterCapabilities(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	h := AccessLog(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		} else {
			t.Error("wrapped writer lost flushing")
		}
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/path?secret=private", nil))
	if !w.Flushed || strings.Contains(output.String(), "private") || !strings.Contains(output.String(), "status=200") {
		t.Fatal(w.Flushed, output.String())
	}
}
