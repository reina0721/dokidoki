package index

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/internal/transport"
)

// Each burst starts with one cold reader and submits the same number of actual
// searches. The collector latency is fixed and no external cluster is involved.
func BenchmarkColdDiscovery(b *testing.B) {
	const width = 24
	var gets, searches atomic.Int64
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_resolve/index/search-*-video-elasticsearch":
			gets.Add(1)
			time.Sleep(25 * time.Millisecond)
			fmt.Fprint(w, `{"indices":[{"name":"catalog"}]}`)
		case "/catalog/_search":
			searches.Add(1)
			fmt.Fprint(w, `{"hits":{"hits":[]}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer peer.Close()
	client := transport.New(peer.URL, "fixture", "test", peer.Client().Transport)
	elapsed := make([]time.Duration, 0, b.N*width)
	b.ResetTimer()
	for range b.N {
		idx := New("", client)
		start := make(chan struct{})
		latencies := make([]time.Duration, width)
		var ready, done sync.WaitGroup
		ready.Add(width)
		for j := range width {
			done.Go(func() {
				ready.Done()
				<-start
				at := time.Now()
				if _, err := idx.Search(b.Context(), "fixture"); err != nil {
					b.Error(err)
				}
				latencies[j] = time.Since(at)
			})
		}
		ready.Wait()
		close(start)
		done.Wait()
		elapsed = append(elapsed, latencies...)
	}
	b.StopTimer()
	slices.Sort(elapsed)
	b.ReportMetric(float64(gets.Load())/float64(b.N), "resolve_GETs/burst")
	b.ReportMetric(float64(searches.Load())/float64(b.N), "search_POSTs/burst")
	b.ReportMetric(float64(elapsed[(len(elapsed)-1)/2].Microseconds())/1000, "p50_ms")
	b.ReportMetric(float64(elapsed[(len(elapsed)*95-1)/100].Microseconds())/1000, "p95_ms")
}
