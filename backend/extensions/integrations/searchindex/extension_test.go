package searchindex_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	searchindexext "github.com/reina0721/dokidoki/backend/extensions/integrations/searchindex"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type unitRecorder struct {
	units []host.Unit
}

func (r *unitRecorder) Add(u host.Unit) error {
	r.units = append(r.units, u)
	return nil
}

type fakeRouter struct {
	mu   sync.RWMutex
	top  storage.Topology
	subs map[int]func(storage.Topology)
	next int
}

func newFakeRouter(top storage.Topology) *fakeRouter {
	return &fakeRouter{top: top.Clone(), subs: map[int]func(storage.Topology){}}
}

func (r *fakeRouter) ClusterMode() storage.ClusterMode { return storage.ClusterSingleNode }
func (r *fakeRouter) Snapshot() storage.Topology {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.top.Clone()
}
func (r *fakeRouter) Subscribe(fn func(storage.Topology)) func() {
	r.mu.Lock()
	r.next++
	id := r.next
	r.subs[id] = fn
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		delete(r.subs, id)
		r.mu.Unlock()
	}
}
func (r *fakeRouter) Update(top storage.Topology) {
	r.mu.Lock()
	r.top = top.Clone()
	fns := make([]func(storage.Topology), 0, len(r.subs))
	for _, fn := range r.subs {
		fns = append(fns, fn)
	}
	r.mu.Unlock()
	for _, fn := range fns {
		fn(top.Clone())
	}
}
func (r *fakeRouter) ResolveRole(role string) (storage.Endpoint, bool) {
	return r.Snapshot().ResolveRole(role)
}
func (r *fakeRouter) ResolveExtension(manifestID, group string, supported ...storage.EngineKind) (storage.Endpoint, error) {
	return r.Snapshot().ResolveExtension(manifestID, group, supported...)
}
func (r *fakeRouter) StoresByKind(kind storage.EngineKind) []storage.Endpoint {
	return r.Snapshot().StoresByKind(kind)
}
func (r *fakeRouter) RedactedView() storage.TopologyView { return r.Snapshot().RedactedView() }

type proberSink struct {
	probers map[string]storage.EndpointProber
}

func (s *proberSink) AddProber(p storage.EndpointProber) error {
	if s.probers == nil {
		s.probers = map[string]storage.EndpointProber{}
	}
	s.probers[p.ID] = p
	return nil
}

type slotReporterSink struct {
	reporters map[string]storage.SlotStatusReporter
}

func (s *slotReporterSink) AddSlotReporter(rep storage.SlotStatusReporter) error {
	if s.reporters == nil {
		s.reporters = map[string]storage.SlotStatusReporter{}
	}
	s.reporters[rep.ID] = rep
	return nil
}

func TestLoadAndBindDefaultEmbeddedCJKPinyinEngine(t *testing.T) {
	cfg, err := searchindexext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	c, err := searchindexext.Bind(searchindexext.Inputs{Settings: cfg})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if !c.Enabled() {
		t.Fatal("expected zero-config embedded search engine Enabled() == true")
	}

	if err := c.EnsureSchema(t.Context(), []string{"miku, 初音未来"}); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}
	if err := c.Upsert(t.Context(), search.Document{
		ID:          "v1",
		Kind:        "video",
		Title:       "初音未来演唱会",
		Body:        "初音未来全场实录高清",
		Tags:        []string{"音乐", "live"},
		AuthorUID:   100,
		Partition:   "music",
		Views:       500,
		PublishedAt: 1500,
		Embedding:   []float32{0.6, 0.8},
	}); err != nil {
		t.Fatalf("Upsert v1: %v", err)
	}
	if err := c.Upsert(t.Context(), search.Document{
		ID:          "v2",
		Kind:        "video",
		Title:       "二次元日常",
		Body:        "生活记录",
		Tags:        []string{"日常"},
		AuthorUID:   200,
		Partition:   "life",
		Views:       100,
		PublishedAt: 2000,
		Embedding:   []float32{0.8, 0.6},
	}); err != nil {
		t.Fatalf("Upsert v2: %v", err)
	}

	// Search via synonym ("miku" -> "初音未来").
	res, err := c.Search(t.Context(), search.Query{Keyword: "miku", Kinds: []string{"video"}})
	if err != nil || len(res.Hits) != 1 || res.Hits[0].ID != "v1" {
		t.Fatalf("synonym search = %+v, err=%v", res, err)
	}
	// Search via pinyin initials ("cywl").
	res, err = c.Search(t.Context(), search.Query{Keyword: "cywl"})
	if err != nil || len(res.Hits) != 1 || res.Hits[0].ID != "v1" {
		t.Fatalf("pinyin search = %+v, err=%v", res, err)
	}
	// Suggest via pinyin initials.
	sugs, err := c.Suggest(t.Context(), "cywl", 5)
	if err != nil || !slices.Equal(sugs, []string{"初音未来演唱会"}) {
		t.Fatalf("Suggest = %v, err=%v", sugs, err)
	}
	// Delete removes document cleanly.
	if err := c.Delete(t.Context(), "video", "v1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	res, err = c.Search(t.Context(), search.Query{Keyword: "初音未来"})
	if err != nil || len(res.Hits) != 0 {
		t.Fatalf("expected 0 hits after delete, got %+v err=%v", res, err)
	}
}

func TestSearchIndexHotSwapAndProbers(t *testing.T) {
	var meiliHealth, meiliSearches atomic.Int32
	meiliSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer meili-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/health":
			meiliHealth.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"available"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/search"):
			meiliSearches.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"hits":[{"id":"m1","kind":"video","title":"Meili Hit","_rankingScore":0.95,"_formatted":{"title":"<em>Meili</em> Hit"}}],"estimatedTotalHits":1,"processingTimeMs":2}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"taskUid":1}`))
		}
	}))
	defer meiliSrv.Close()

	var esHealth, esSearches atomic.Int32
	esSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			esHealth.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"cluster_name":"test-es"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/_search"):
			esSearches.Add(1)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"took":3,"hits":{"total":{"value":1},"hits":[{"_id":"video:e1","_score":5.0,"_source":{"id":"e1","kind":"video","title":"ES Hit"}}]}}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"acknowledged":true}`))
		}
	}))
	defer esSrv.Close()

	unhealthySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer unhealthySrv.Close()

	router := newFakeRouter(storage.Topology{Version: 1})
	cfg, err := searchindexext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var rec unitRecorder
	var pSink proberSink
	var rSink slotReporterSink
	c, err := searchindexext.Bind(searchindexext.Inputs{
		Units:         &rec,
		Settings:      cfg,
		Client:        meiliSrv.Client(),
		Topology:      router,
		Probers:       &pSink,
		SlotReporters: &rSink,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}

	// Verify all 4 prober IDs.
	var gotIDs []string
	for id := range pSink.probers {
		gotIDs = append(gotIDs, id)
	}
	slices.Sort(gotIDs)
	if !slices.Equal(gotIDs, []string{"elasticsearch", "embedded", "meilisearch", "opensearch"}) {
		t.Fatalf("unexpected prober IDs: %v", gotIDs)
	}
	if res := pSink.probers["embedded"].Probe(t.Context(), storage.Endpoint{ID: "emb", Driver: "embedded"}); !res.Reachable {
		t.Fatalf("embedded probe failed: %+v", res)
	}
	if res := pSink.probers["meilisearch"].Probe(t.Context(), storage.Endpoint{ID: "ms", Driver: "meilisearch", URI: meiliSrv.URL, Password: "meili-secret"}); !res.Reachable {
		t.Fatalf("meilisearch probe failed: %+v", res)
	}
	if res := pSink.probers["elasticsearch"].Probe(t.Context(), storage.Endpoint{ID: "es", Driver: "elasticsearch", URI: esSrv.URL}); !res.Reachable {
		t.Fatalf("elasticsearch probe failed: %+v", res)
	}
	if res := pSink.probers["opensearch"].Probe(t.Context(), storage.Endpoint{ID: "os", Driver: "opensearch", URI: unhealthySrv.URL}); res.Reachable || res.Error == "" {
		t.Fatalf("expected unhealthy opensearch probe, got %+v", res)
	}

	app, err := host.New(host.Plan{Units: rec.units}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	defer func() { _ = app.Stop(context.Background()) }()

	// Gen 1: embedded default.
	statuses := rSink.reporters["searchindex"].Report()
	if len(statuses) != 1 || statuses[0].Driver != "embedded" || statuses[0].ActiveGeneration != 1 {
		t.Fatalf("unexpected initial status: %+v", statuses)
	}

	// Hot-swap to Meilisearch (Gen 2).
	router.Update(storage.Topology{
		Version: 2,
		Stores: map[string]storage.Endpoint{
			"search_meili": {
				ID:       "search_meili",
				Driver:   "meilisearch",
				Kind:     storage.KindSearch,
				Locality: storage.LocalityNetworkShared,
				URI:      meiliSrv.URL,
				Database: "dokidoki_v1",
				Password: "meili-secret",
			},
		},
		Bindings: storage.Bindings{Search: "search_meili"},
	})
	res, err := c.Search(t.Context(), search.Query{Keyword: "Meili"})
	if err != nil || len(res.Hits) != 1 || res.Hits[0].ID != "m1" || res.Hits[0].Snippet != "<em>Meili</em> Hit" {
		t.Fatalf("Meilisearch Search after swap = %+v, err=%v", res, err)
	}
	if meiliHealth.Load() < 2 || meiliSearches.Load() != 1 {
		t.Fatalf("unexpected Meilisearch calls: health=%d search=%d", meiliHealth.Load(), meiliSearches.Load())
	}

	// Hot-swap to OpenSearch/Elasticsearch (Gen 3).
	router.Update(storage.Topology{
		Version: 3,
		Stores: map[string]storage.Endpoint{
			"search_os": {
				ID:       "search_os",
				Driver:   "opensearch",
				Kind:     storage.KindSearch,
				Locality: storage.LocalityNetworkShared,
				URI:      esSrv.URL,
				Database: "dokidoki_v1",
			},
		},
		Bindings: storage.Bindings{Search: "search_os"},
	})
	res, err = c.Search(t.Context(), search.Query{Keyword: "ES"})
	if err != nil || len(res.Hits) != 1 || res.Hits[0].ID != "e1" {
		t.Fatalf("OpenSearch Search after swap = %+v, err=%v", res, err)
	}
	if esHealth.Load() < 2 || esSearches.Load() != 1 {
		t.Fatalf("unexpected ES calls: health=%d search=%d", esHealth.Load(), esSearches.Load())
	}

	// Failed swap to unhealthy endpoint keeps Gen 3 active and records LastSwapError.
	router.Update(storage.Topology{
		Version: 4,
		Stores: map[string]storage.Endpoint{
			"search_bad": {
				ID:       "search_bad",
				Driver:   "elasticsearch",
				Kind:     storage.KindSearch,
				Locality: storage.LocalityNetworkShared,
				URI:      unhealthySrv.URL,
			},
		},
		Bindings: storage.Bindings{Search: "search_bad"},
	})
	statuses = rSink.reporters["searchindex"].Report()
	if len(statuses) != 1 || statuses[0].StoreID != "search_os" || statuses[0].ActiveGeneration != 3 || statuses[0].LastSwapError == "" {
		t.Fatalf("unexpected status after failed swap: %+v", statuses)
	}

	// Hot-swap back to embedded (Gen 4).
	router.Update(storage.Topology{
		Version: 5,
		Stores: map[string]storage.Endpoint{
			"search_emb": {
				ID:       "search_emb",
				Driver:   "embedded",
				Kind:     storage.KindSearch,
				Locality: storage.LocalityEmbeddedLocal,
			},
		},
		Bindings: storage.Bindings{Search: "search_emb"},
	})
	statuses = rSink.reporters["searchindex"].Report()
	if len(statuses) != 1 || statuses[0].Driver != "embedded" || statuses[0].ActiveGeneration != 4 || statuses[0].LastSwapError != "" {
		t.Fatalf("unexpected status after embedded swap: %+v", statuses)
	}
}
