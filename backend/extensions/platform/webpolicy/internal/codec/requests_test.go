package codec

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

type valueLayer struct {
	http.ResponseWriter
	slice []int
}

func (l valueLayer) Unwrap() http.ResponseWriter { return l.ResponseWriter }

type brokenLayer struct {
	http.ResponseWriter
	calls int
	cycle bool
}

func (l *brokenLayer) Unwrap() http.ResponseWriter {
	l.calls++
	if l.cycle {
		return l
	}
	panic("private wrapper failure")
}

func TestRequestWriterLookupHandlesForeignWrappers(t *testing.T) {
	var first, other Requests
	w := httptest.NewRecorder()
	ctx := transport.BeginRequest(t.Context(), operation.Info{})
	done := first.Track(w, ctx)
	wrapped := valueLayer{w, []int{1}}
	other.Encode(wrapped, make(chan int))
	if got, _ := transport.RequestResult(ctx); got != transport.Unclassified {
		t.Fatal("writer lookup crossed instances")
	}
	first.Encode(wrapped, make(chan int))
	if got, _ := transport.RequestResult(ctx); got != transport.EncodingFailure {
		t.Fatal("failed to unwrap a non-comparable value writer")
	}
	done()
	for _, cycle := range []bool{true, false} {
		foreign := &brokenLayer{ResponseWriter: w, cycle: cycle}
		first.Encode(foreign, make(chan int))
		if foreign.calls == 0 || foreign.calls > 64 || w.Body.Len() != 0 {
			t.Fatal("unexpected writes or unbounded traversal of a foreign layer")
		}
	}
	// An external caller may pass a non-comparable writer to the optional facet.
	first.Track(wrapped, ctx)()
	if len(first.active) != 0 {
		t.Fatal("completed request retained")
	}
}

func TestRequestWritersConcurrentlyStayWithTheirDispatch(t *testing.T) {
	var requests Requests
	var wg sync.WaitGroup
	for i := range 48 {
		wg.Go(func() {
			w := httptest.NewRecorder()
			ctx := transport.BeginRequest(t.Context(), operation.Info{})
			done := requests.Track(w, ctx)
			if i%2 == 0 {
				requests.Write(w, make(chan string))
			}
			done()
			// Using the old writer after its handler exits cannot report again.
			requests.Encode(w, make(chan string))
			want := transport.Unclassified
			if i%2 == 0 {
				want = transport.EncodingFailure
			}
			if got, _ := transport.RequestResult(ctx); got != want {
				t.Error("mismatched request completion")
			}
		})
	}
	wg.Wait()
	if len(requests.active) != 0 {
		t.Fatal("an in-flight request was retained after completion")
	}
}

type benchWriter struct{ header http.Header }

func (w *benchWriter) Header() http.Header       { return w.header }
func (*benchWriter) Write(p []byte) (int, error) { return len(p), nil }
func (*benchWriter) WriteHeader(int)             {}

func BenchmarkV1JSONResponse(b *testing.B) {
	for _, mode := range []string{"standalone", "no-observer", "observed"} {
		b.Run(mode, func(b *testing.B) {
			w := &benchWriter{make(http.Header)}
			value := struct{ Success bool }{true}
			ctx := context.Background()
			var r *Requests
			if mode != "standalone" {
				r = new(Requests)
			}
			b.ReportAllocs()
			for b.Loop() {
				if mode == "observed" {
					release := r.Track(w, ctx)
					r.Encode(w, value)
					release()
				} else {
					r.Encode(w, value)
				}
			}
		})
	}
}
