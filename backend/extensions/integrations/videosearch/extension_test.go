package videosearch_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

func TestIndexNameConfiguration(t *testing.T) {
	for _, bad := range []string{"a,b", "*", "?", "_hidden", "x#name", "two words", "a/b", `a\b`, ".", ".."} {
		_, err := transport.Load(t.Context(), section{"VIDEO_SEARCH_TARGET": bad})
		var field *configport.FieldError
		if !errors.As(err, &field) || field.Field != "VIDEO_SEARCH_TARGET" {
			t.Errorf("index %q: %v", bad, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := transport.Load(ctx, section{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestRegistrationBorrowsTransportAndCachesPerInstance(t *testing.T) {
	var metadata, hits, writes, removals atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_resolve/index/search-*-video-elasticsearch":
			metadata.Add(1)
			fmt.Fprint(w, `{"aliases":[{"name":"pinned-video"}]}`)
		case "/pinned-video/_search":
			hits.Add(1)
			fmt.Fprint(w, `{"hits":{"hits":[]}}`)
		case "/pinned-video/_doc/3":
			writes.Add(1)
			fmt.Fprint(w, `{"result":"updated"}`)
		case "/pinned-video/_delete_by_query":
			removals.Add(1)
			fmt.Fprint(w, `{"deleted":1,"failures":[]}`)
		default:
			t.Error(r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s, err := videosearch.LoadAccess(t.Context(), section{"VIDEO_SEARCH_ENDPOINTS": srv.URL, "VIDEO_SEARCH_SHARED_USER": "test", "VIDEO_SEARCH_SHARED_PASSWORD": "test"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		ports, err := videosearch.BindSearch(videosearch.Inputs{Settings: s, Client: srv.Client()})
		reader, writer := ports.Candidates, ports.Projections
		if err != nil || !reader.Enabled() || !writer.Enabled() {
			t.Fatal(err)
		}
		for range 2 {
			ids, err := reader.Candidates(t.Context(), api.Query{Keyword: "search"})
			if err != nil || ids.IDs == nil || len(ids.IDs) != 0 {
				t.Fatalf("ids %v err %v", ids, err)
			}
		}
		if err := writer.Publish(t.Context(), api.Projection{VideoID: 3}); err != nil {
			t.Fatal(err)
		}
		if err := writer.Delete(t.Context(), 3); err != nil {
			t.Fatal(err)
		}
	}
	if metadata.Load() != 2 || hits.Load() != 4 || writes.Load() != 2 || removals.Load() != 2 {
		t.Errorf("metadata=%d search=%d put=%d delete=%d", metadata.Load(), hits.Load(), writes.Load(), removals.Load())
	}
}

type tracedSection struct {
	keys   []string
	values section
}

func (s *tracedSection) Lookup(key string) (string, bool) {
	s.keys = append(s.keys, key)
	return s.values.Lookup(key)
}

func TestLoadLooksUpOnlyDeclaredSearchKeys(t *testing.T) {
	keys := []string{"VIDEO_SEARCH_ENDPOINTS", "VIDEO_SEARCH_SHARED_USER", "VIDEO_SEARCH_SHARED_PASSWORD", "VIDEO_SEARCH_TARGET"}
	for _, values := range []section{{}, {keys[0]: "node", keys[1]: "u", keys[2]: "p", keys[3]: "catalog"}} {
		input := &tracedSection{values: values}
		cfg, err := transport.Load(t.Context(), input)
		want := transport.Settings{Hosts: values[keys[0]], User: values[keys[1]], Password: values[keys[2]], Index: values[keys[3]]}
		if err != nil || cfg != want || !slices.Equal(keys, input.keys) {
			t.Fatalf("incorrect settings or lookups: %v, keys %v", err, input.keys)
		}
	}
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

func TestZeroConfigEmbeddedVideoSearchCJKAndPinyin(t *testing.T) {
	cfg, err := videosearch.LoadAccess(t.Context(), section{})
	if err != nil {
		t.Fatalf("LoadAccess: %v", err)
	}
	ports, err := videosearch.BindSearch(videosearch.Inputs{Settings: cfg, Client: &http.Client{}})
	if err != nil {
		t.Fatalf("BindSearch: %v", err)
	}
	if !ports.Candidates.Enabled() || !ports.Projections.Enabled() {
		t.Fatal("expected zero-config embedded video search enabled")
	}
	if _, ok := ports.Candidates.(api.ProjectionWriter); ok {
		t.Fatal("reader exposes projection writes")
	}
	if _, ok := ports.Projections.(api.CandidateReader); ok {
		t.Fatal("writer exposes candidate reads")
	}

	if err := ports.Projections.Publish(t.Context(), api.Projection{
		VideoID:     42,
		Title:       json.RawMessage(`"初音未来演唱会"`),
		Description: json.RawMessage(`"现场高清版"`),
		Tags:        json.RawMessage(`["音乐","Vocaloid"]`),
	}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	// Search by Chinese title and by pinyin initials.
	got, err := ports.Candidates.Candidates(t.Context(), api.Query{Keyword: "初音未来"})
	if err != nil || !slices.Equal(got.IDs, []int64{42}) {
		t.Fatalf("CJK Candidates = %+v, err=%v", got, err)
	}
	got, err = ports.Candidates.Candidates(t.Context(), api.Query{Keyword: "cywl"})
	if err != nil || !slices.Equal(got.IDs, []int64{42}) {
		t.Fatalf("Pinyin Candidates = %+v, err=%v", got, err)
	}

	if err := ports.Projections.Delete(t.Context(), 42); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got, err = ports.Candidates.Candidates(t.Context(), api.Query{Keyword: "初音未来"})
	if err != nil || len(got.IDs) != 0 {
		t.Fatalf("expected empty candidates after delete, got %+v err=%v", got, err)
	}
}

func TestVideoSearchHotSwapEmbeddedMeilisearchAndElasticsearch(t *testing.T) {
	var meiliCalls atomic.Int32
	meiliSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ms-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/health":
			fmt.Fprint(w, `{"status":"available"}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/search"):
			meiliCalls.Add(1)
			fmt.Fprint(w, `{"hits":[{"videoId":101},{"videoId":202}]}`)
		default:
			fmt.Fprint(w, `{"taskUid":1}`)
		}
	}))
	defer meiliSrv.Close()

	var esCalls atomic.Int32
	esSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			fmt.Fprint(w, `{"cluster_name":"video-es"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/video_idx/_search":
			esCalls.Add(1)
			fmt.Fprint(w, `{"hits":{"hits":[{"_source":{"videoId":303}}]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer esSrv.Close()

	unhealthySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer unhealthySrv.Close()

	router := newFakeRouter(storage.Topology{Version: 1})
	cfg, err := videosearch.LoadAccess(t.Context(), section{})
	if err != nil {
		t.Fatalf("LoadAccess: %v", err)
	}
	sink := &discoveryUnit{}
	ports, err := videosearch.BindSearch(videosearch.Inputs{
		Units:    sink,
		Settings: cfg,
		Client:   meiliSrv.Client(),
		Topology: router,
	})
	if err != nil {
		t.Fatalf("BindSearch: %v", err)
	}
	if sink.unit.ID != "integrations.videosearch.index" {
		t.Fatalf("expected lifecycle unit registered when topology is set, got %q", sink.unit.ID)
	}

	app, err := host.New(host.Plan{Units: []host.Unit{sink.unit}}, host.Options{ShutdownTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	defer func() { _ = app.Stop(context.Background()) }()

	// Gen 1: embedded.
	if err := ports.Projections.Publish(t.Context(), api.Projection{VideoID: 7, Title: json.RawMessage(`"测试视频"`)}); err != nil {
		t.Fatalf("Publish embedded: %v", err)
	}
	got, err := ports.Candidates.Candidates(t.Context(), api.Query{Keyword: "cssp"})
	if err != nil || !slices.Equal(got.IDs, []int64{7}) {
		t.Fatalf("embedded Candidates = %+v, err=%v", got, err)
	}

	// Gen 2: hot-swap to Meilisearch.
	router.Update(storage.Topology{
		Version: 2,
		Stores: map[string]storage.Endpoint{
			"vs_meili": {
				ID:       "vs_meili",
				Driver:   "meilisearch",
				Kind:     storage.KindSearch,
				Locality: storage.LocalityNetworkShared,
				URI:      meiliSrv.URL,
				Database: "videos",
				Password: "ms-key",
			},
		},
		Bindings: storage.Bindings{Search: "vs_meili"},
	})
	got, err = ports.Candidates.Candidates(t.Context(), api.Query{Keyword: "meili"})
	if err != nil || !slices.Equal(got.IDs, []int64{101, 202}) || meiliCalls.Load() != 1 {
		t.Fatalf("Meilisearch Candidates = %+v, calls=%d, err=%v", got, meiliCalls.Load(), err)
	}

	// Gen 3: hot-swap to Elasticsearch/OpenSearch.
	router.Update(storage.Topology{
		Version: 3,
		Stores: map[string]storage.Endpoint{
			"vs_es": {
				ID:       "vs_es",
				Driver:   "opensearch",
				Kind:     storage.KindSearch,
				Locality: storage.LocalityNetworkShared,
				URI:      esSrv.URL,
				Database: "video_idx",
			},
		},
		Bindings: storage.Bindings{Search: "vs_es"},
	})
	got, err = ports.Candidates.Candidates(t.Context(), api.Query{Keyword: "es"})
	if err != nil || !slices.Equal(got.IDs, []int64{303}) || esCalls.Load() != 1 {
		t.Fatalf("OpenSearch Candidates = %+v, calls=%d, err=%v", got, esCalls.Load(), err)
	}

	// Failed swap to unhealthy search backend preserves active OpenSearch gen 3.
	router.Update(storage.Topology{
		Version: 4,
		Stores: map[string]storage.Endpoint{
			"vs_bad": {
				ID:       "vs_bad",
				Driver:   "elasticsearch",
				Kind:     storage.KindSearch,
				Locality: storage.LocalityNetworkShared,
				URI:      unhealthySrv.URL,
			},
		},
		Bindings: storage.Bindings{Search: "vs_bad"},
	})
	got, err = ports.Candidates.Candidates(t.Context(), api.Query{Keyword: "still-es"})
	if err != nil || !slices.Equal(got.IDs, []int64{303}) {
		t.Fatalf("expected active OpenSearch preserved after failed swap, got %+v err=%v", got, err)
	}
}
