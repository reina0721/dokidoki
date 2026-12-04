package editions_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type cutPoint struct {
	phase            string
	id               int64
	reached, release chan struct{}
	done             sync.Once
	code             int
}

func (g *cutPoint) resume() { g.done.Do(func() { close(g.release) }) }
func (g *cutPoint) await(t *testing.T) {
	t.Helper()
	select {
	case <-g.reached:
	case <-time.After(7 * time.Second):
		t.Fatal("video operation never reached", g.phase, g.id)
	}
}

type videoProtocol struct {
	*httptest.Server
	mu    sync.Mutex
	docs  map[int64]wire
	calls map[int64]int
	cut   *cutPoint
	fails bool
}

func videoUpstream(t *testing.T) *videoProtocol {
	t.Helper()
	p := &videoProtocol{docs: map[int64]wire{}, calls: map[int64]int{}}
	p.Server = httptest.NewServer(http.HandlerFunc(p.handle))
	t.Cleanup(p.Close)
	return p
}
func (p *videoProtocol) arm(t *testing.T, phase string, id int64, code int) *cutPoint {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cut != nil {
		t.Fatal("another video barrier is armed")
	}
	g := &cutPoint{phase: phase, id: id, reached: make(chan struct{}), release: make(chan struct{}), code: code}
	p.cut = g
	t.Cleanup(g.resume)
	return g
}
func (p *videoProtocol) barrier(ctx context.Context, phase string, id int64) int {
	p.mu.Lock()
	g := p.cut
	if g == nil || g.phase != phase || g.id != id {
		p.mu.Unlock()
		return 204
	}
	p.cut = nil
	p.mu.Unlock()
	close(g.reached)
	select {
	case <-g.release:
		return g.code
	case <-ctx.Done():
		return 503
	}
}
func (p *videoProtocol) setFailure(v bool) { p.mu.Lock(); p.fails = v; p.mu.Unlock() }
func (p *videoProtocol) has(id int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.docs[id]
	return ok
}
func (p *videoProtocol) handle(w http.ResponseWriter, r *http.Request) {
	if path, ok := strings.CutPrefix(r.URL.Path, "/checkpoint/"); ok {
		stage, key, ok := strings.Cut(path, "/")
		id, err := strconv.ParseInt(key, 10, 64)
		if r.Method != "POST" || !ok || err != nil {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(p.barrier(r.Context(), stage, id))
		return
	}
	user, pw, ok := r.BasicAuth()
	if !ok || pw != "protocol-"+user {
		w.WriteHeader(401)
		return
	}
	var id int64
	var doc wire
	var err error
	switch {
	case r.Method == "POST" && r.URL.Path == "/films/_search":
		if user != "reader" {
			w.WriteHeader(403)
			return
		}
		var q struct {
			Query struct {
				Term struct{ Query string } `json:"query_string"`
			}
			Source []string `json:"_source"`
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.Query.Term.Query == "" || !slices.Equal(q.Source, []string{"kvid"}) {
			w.WriteHeader(400)
			return
		}
		p.mu.Lock()
		var ids []int64
		for id, d := range p.docs {
			if strings.Contains(strings.ToLower(string(d["title"])), strings.ToLower(q.Query.Term.Query)) {
				ids = append(ids, id)
			}
		}
		p.mu.Unlock()
		slices.Sort(ids)
		hits := []any{}
		for _, id := range ids {
			hits = append(hits, map[string]any{"_source": map[string]int64{"kvid": id}})
		}
		json.NewEncoder(w).Encode(map[string]any{"hits": map[string]any{"hits": hits}})
		return
	case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, "/films/_doc/"):
		id, err = strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/films/_doc/"), 10, 64)
		if err != nil || json.NewDecoder(r.Body).Decode(&doc) != nil || string(doc["kvid"]) != strconv.FormatInt(id, 10) || len(doc["title"]) == 0 {
			w.WriteHeader(400)
			return
		}
	case r.Method == "POST" && r.URL.Path == "/films/_delete_by_query":
		var q struct {
			Query struct{ Term struct{ KVID int64 } }
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		id = q.Query.Term.KVID
	default:
		http.NotFound(w, r)
		return
	}
	if user != "writer" || r.URL.Query().Get("refresh") != "true" || id <= 0 {
		w.WriteHeader(403)
		return
	}
	p.mu.Lock()
	p.calls[id]++
	offline := p.fails
	p.mu.Unlock()
	if offline {
		http.Error(w, "offline", 503)
		return
	}
	if p.barrier(r.Context(), "before-write", id) != 204 {
		w.WriteHeader(503)
		return
	}
	p.mu.Lock()
	if doc == nil {
		delete(p.docs, id)
	} else {
		p.docs[id] = doc
	}
	p.mu.Unlock()
	if p.barrier(r.Context(), "remote-written", id) != 204 {
		w.WriteHeader(503)
		return
	}
	if doc == nil {
		fmt.Fprint(w, `{"deleted":1}`)
	} else {
		fmt.Fprint(w, `{"result":"updated"}`)
	}
}
func (p *videoProtocol) env() []string {
	return []string{"ELASTICSEARCH_CLUSTER_HOST=" + p.URL, "ELASTICSEARCH_VIDEO_INDEX=films", "ELASTICSEARCH_READ_USERNAME=reader", "ELASTICSEARCH_READ_PASSWORD=protocol-reader", "ELASTICSEARCH_WRITE_USERNAME=writer", "ELASTICSEARCH_WRITE_PASSWORD=protocol-writer", "VIDEO_TEST_BARRIER=" + p.URL + "/checkpoint", "VIDEO_INDEX_REPAIR_POLL=15ms", "VIDEO_INDEX_REPAIR_ATTEMPT_TIMEOUT=700ms", "VIDEO_INDEX_REPAIR_HOLD=10s", "VIDEO_INDEX_REPAIR_LEASE=3s", "VIDEO_INDEX_REPAIR_INVENTORY_INTERVAL=10m", "VIDEO_INDEX_REPAIR_MAX_ATTEMPTS=4", "VIDEO_INDEX_REPAIR_BACKOFF=30ms", "VIDEO_INDEX_REPAIR_MAX_BACKOFF=80ms", "HISTORY_WATCH_MODE=sync"}
}
