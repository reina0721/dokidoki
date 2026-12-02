package index

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/internal/transport"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

type inspectingTransport func(*http.Request) (*http.Response, error)

func (f inspectingTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func pendingWaiters(t *testing.T, s *Index, count int) {
	t.Helper()
	end := time.Now().Add(3 * time.Second)
	for time.Now().Before(end) {
		s.lookup.mu.Lock()
		f := s.lookup.pending
		ok := f != nil && f.waiters == count
		s.lookup.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("metadata participants did not reach", count)
}

func asyncCall(fn func() error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- fn() }()
	return done
}
func waitFor[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for test event")
	}
	var zero T
	return zero
}

func TestDiscoveryKeepsLiveWaiterAndSeparatePrincipals(t *testing.T) {
	first, release := make(chan struct{}), make(chan struct{})
	var metadata, reads, writes atomic.Int32
	peer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, _ := r.BasicAuth()
		switch {
		case strings.HasPrefix(r.URL.Path, "/_resolve/") && user == "reader":
			if metadata.Add(1) == 1 {
				close(first)
			}
			select {
			case <-release:
				fmt.Fprint(w, `{"aliases":[{"name":"shared"}]}`)
			case <-r.Context().Done():
				t.Error("live metadata lost its remaining participant")
			}
		case r.URL.Path == "/shared/_search" && user == "reader":
			reads.Add(1)
			fmt.Fprint(w, `{"hits":{"hits":[]}}`)
		case r.URL.Path == "/shared/_doc/1" && user == "writer":
			writes.Add(1)
			fmt.Fprint(w, `{"result":"updated"}`)
		default:
			t.Error("wrong metadata/data principal or path")
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(peer.Close)
	unblock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unblock)
	borrowed := inspectingTransport(func(r *http.Request) (*http.Response, error) {
		info, ok := operation.From(r.Context())
		want := "leader"
		if strings.HasSuffix(r.URL.Path, "/_search") {
			want = "survivor"
		}
		if strings.Contains(r.URL.Path, "/_doc/") {
			want = "next-write"
		}
		if !ok || info.Name != want {
			t.Error("metadata or business request used another participant context", info.Name, want)
		}
		return peer.Client().Transport.RoundTrip(r)
	})
	reader := New("", transport.New(peer.URL, "reader", "fixture", borrowed))
	writer := reader.WithWriteTransport(transport.New(peer.URL, "writer", "fixture", borrowed))
	leader, cancelLead := context.WithCancel(operation.With(t.Context(), operation.Info{Name: "leader"}))
	defer cancelLead()
	firstCall := asyncCall(func() error { return writer.Put(leader, 1, map[string]any{}) })
	waitFor(t, first)
	guest, cancelGuest := context.WithCancel(t.Context())
	defer cancelGuest()
	waiter := asyncCall(func() error { _, err := reader.Search(guest, "fixture"); return err })
	live := asyncCall(func() error {
		_, err := reader.Search(operation.With(t.Context(), operation.Info{Name: "survivor"}), "fixture")
		return err
	})
	pendingWaiters(t, reader, 3)
	cancelLead()
	cancelGuest()
	for _, done := range []<-chan error{firstCall, waiter} {
		if err := waitFor(t, done); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	unblock()
	if err := waitFor(t, live); err != nil {
		t.Fatal(err)
	}
	if err := writer.Put(operation.With(t.Context(), operation.Info{Name: "next-write"}), 1, map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if metadata.Load() != 1 || reads.Load() != 1 || writes.Load() != 1 {
		t.Fatal(metadata.Load(), reads.Load(), writes.Load())
	}
}

func TestRetiringDiscoveryRejectsLateSuccess(t *testing.T) {
	entered, unwanted, giveResponse := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
			<-giveResponse
			fmt.Fprint(w, `{"indices":[{"name":"abandoned"}]}`)
			return
		}
		fmt.Fprint(w, `{"indices":[{"name":"replacement"}]}`)
	}))
	t.Cleanup(peer.Close)
	unblock := sync.OnceFunc(func() { close(giveResponse) })
	t.Cleanup(unblock)
	var first atomic.Bool
	rt := inspectingTransport(func(r *http.Request) (*http.Response, error) {
		if first.CompareAndSwap(false, true) {
			context.AfterFunc(r.Context(), func() { close(unwanted) })
			// Simulate a peer transport that defies cancellation and returns success late.
			r = r.Clone(context.WithoutCancel(r.Context()))
		}
		return http.DefaultTransport.RoundTrip(r)
	})
	idx := New("", transport.New(peer.URL, "read", "fixture", rt))
	leader, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := asyncCall(func() error { _, _, err := idx.indexName(leader); return err })
	waitFor(t, entered)
	cancel()
	if err := waitFor(t, done); err != context.Canceled {
		t.Fatal(err)
	}
	waitFor(t, unwanted)
	short, stop := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer stop()
	if _, upstream, err := idx.indexName(short); err != context.DeadlineExceeded || upstream {
		t.Fatal("retirement wait charged to upstream", upstream, err)
	}
	if calls.Load() != 1 {
		t.Fatal("unbounded overlapping discovery", calls.Load())
	}
	unblock()
	name, _, err := idx.indexName(t.Context())
	if name != "replacement" || err != nil || calls.Load() != 2 {
		t.Fatal(name, err, calls.Load())
	}
	name, _, err = idx.indexName(t.Context())
	if name != "replacement" || err != nil || calls.Load() != 2 {
		t.Fatal("late result changed cache", name, err, calls.Load())
	}
}

func TestDiscoveryRetriesWithinSurvivingBudget(t *testing.T) {
	entered := make(chan struct{})
	var gets atomic.Int32
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gets.Add(1) == 1 {
			close(entered)
			<-r.Context().Done()
			return
		}
		fmt.Fprint(w, `{"indices":[{"name":"fresh"}]}`)
	}))
	t.Cleanup(peer.Close)
	idx := New("", transport.New(peer.URL, "read", "fixture", nil))
	leader, stop := context.WithTimeout(t.Context(), 400*time.Millisecond)
	defer stop()
	first := asyncCall(func() error { _, _, err := idx.indexName(leader); return err })
	waitFor(t, entered)
	second := asyncCall(func() error {
		name, _, err := idx.indexName(t.Context())
		if err == nil && name != "fresh" {
			return errors.New("incorrect replacement name")
		}
		return err
	})
	pendingWaiters(t, idx, 2)
	short, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer cancel()
	if _, charged, err := idx.indexName(short); err != context.DeadlineExceeded || charged {
		t.Fatal("isolated waiter budget charged a dependency failure", charged, err)
	}
	if err := waitFor(t, first); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if err := waitFor(t, second); err != nil || gets.Load() != 2 {
		t.Fatal(err, gets.Load())
	}
}

func TestSharedMetadataFailureCanBeRetried(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var gets atomic.Int32
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gets.Add(1) == 1 {
			close(entered)
			<-release
			fmt.Fprint(w, `{"indices":[{"name":"one"},{"name":"two"}]}`)
			return
		}
		fmt.Fprint(w, `{"aliases":[{"name":"confirmed"}]}`)
	}))
	t.Cleanup(peer.Close)
	unblock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unblock)
	idx := New("", transport.New(peer.URL, "read", "fixture", nil))
	resolve := func() error { _, _, err := idx.indexName(t.Context()); return err }
	first := asyncCall(resolve)
	waitFor(t, entered)
	second := asyncCall(resolve)
	pendingWaiters(t, idx, 2)
	unblock()
	for _, done := range []<-chan error{first, second} {
		if err := waitFor(t, done); err == nil || !strings.Contains(err.Error(), "multiple video indices") {
			t.Fatal(err)
		}
	}
	if name, _, err := idx.indexName(t.Context()); name != "confirmed" || err != nil || gets.Load() != 2 {
		t.Fatal(name, err, gets.Load())
	}
}

func TestShutdownDeadlineRetainsUncooperativeDiscovery(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		fmt.Fprint(w, `{"aliases":[]}`)
	}))
	t.Cleanup(peer.Close)
	unblock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unblock)
	rt := inspectingTransport(func(r *http.Request) (*http.Response, error) {
		return http.DefaultTransport.RoundTrip(r.Clone(context.WithoutCancel(r.Context())))
	})
	idx := New("", transport.New(peer.URL, "read", "fixture", rt))
	caller := asyncCall(func() error { _, _, err := idx.indexName(t.Context()); return err })
	waitFor(t, entered)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	if err := idx.StopDiscovery(ctx); err != context.DeadlineExceeded {
		t.Fatal("unfinished physical work was reported as stopped", err)
	}
	if err := waitFor(t, caller); err != errStopping {
		t.Fatal(err)
	}
	if _, charge, err := idx.indexName(t.Context()); err != errStopping || charge {
		t.Fatal("accepted new work during stop", charge, err)
	}
	unblock()
	retry, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	if err := idx.StopDiscovery(retry); err != nil {
		t.Fatal(err)
	}
}
