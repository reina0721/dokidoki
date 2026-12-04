package transport_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/index"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
)

func TestSearchSingleNodeRequests(t *testing.T) {
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var attempts atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				if r.URL.Path != "/proxy/catalog/_search" {
					t.Errorf("unexpected path %q", r.URL.Path)
				}
				w.Header().Set("Location", "/redirect")
				w.WriteHeader(status)
			}))
			defer provider.Close()
			client := index.New("catalog", transport.New(provider.URL+"/proxy/", "user", "pass", nil))
			if _, err := client.Search(t.Context(), "test"); err == nil || attempts.Load() != 1 {
				t.Fatalf("expected one rejected request, got %d, %v", attempts.Load(), err)
			}
		})
	}
}

type budgetTransport struct {
	base    http.RoundTripper
	budgets []time.Duration
	peers   []string
}

func (s *budgetTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	deadline, ok := r.Context().Deadline()
	if !ok {
		return nil, fmt.Errorf("missing node deadline")
	}
	s.budgets = append(s.budgets, time.Until(deadline))
	s.peers = append(s.peers, r.URL.Host)
	return s.base.RoundTrip(r)
}

func TestEachNodeReceivesItsOwnEightSecondBudget(t *testing.T) {
	var calls atomic.Int32
	firstCancelled := make(chan struct{})
	serve := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Consume the query body so net/http can observe the connection closing.
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
			return
		}
		if calls.Add(1) == 1 {
			select {
			case <-r.Context().Done():
				close(firstCancelled)
			case <-time.After(15 * time.Second):
				t.Error("first ES node never saw cancellation")
			}
			return
		}
		fmt.Fprint(w, `{"hits":{"hits":[{"_source":{"videoId":9}}]}}`)
	})
	a := httptest.NewTLSServer(serve)
	defer a.Close()
	b := httptest.NewTLSServer(serve)
	defer b.Close()
	captures := &budgetTransport{base: a.Client().Transport}
	client := index.New("aliased-index", transport.New(a.URL+","+b.URL, "user", "test", captures))
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	ids, err := client.Search(ctx, "query")
	if err != nil || !slices.Equal(ids, []int64{9}) {
		t.Fatalf("second node search: ids %v, err %v", ids, err)
	}
	select {
	case <-firstCancelled:
	case <-ctx.Done():
		t.Fatal("first node not cancelled")
	}
	if calls.Load() != 2 || len(captures.peers) != 2 || captures.peers[0] == captures.peers[1] {
		t.Fatal("wrong failover", calls.Load(), captures.peers)
	}
	for i, budget := range captures.budgets {
		if budget < 7*time.Second || budget > 8*time.Second {
			t.Errorf("node %d budget %v, want eight seconds", i, budget)
		}
	}
}
