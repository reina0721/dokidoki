package engine_test

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/searchindex/internal/engine"
)

type testSearchRouter struct {
	mu   sync.RWMutex
	top  storage.Topology
	subs []func(storage.Topology)
}

func (r *testSearchRouter) ClusterMode() storage.ClusterMode { return storage.ClusterSingleNode }
func (r *testSearchRouter) Snapshot() storage.Topology {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.top.Clone()
}
func (r *testSearchRouter) Subscribe(fn func(storage.Topology)) func() {
	r.mu.Lock()
	r.subs = append(r.subs, fn)
	r.mu.Unlock()
	return func() {}
}
func (r *testSearchRouter) ResolveRole(role string) (storage.Endpoint, bool) {
	return r.Snapshot().ResolveRole(role)
}
func (r *testSearchRouter) ResolveExtension(id, g string, s ...storage.EngineKind) (storage.Endpoint, error) {
	return r.Snapshot().ResolveExtension(id, g, s...)
}
func (r *testSearchRouter) StoresByKind(k storage.EngineKind) []storage.Endpoint {
	return r.Snapshot().StoresByKind(k)
}
func (r *testSearchRouter) RedactedView() storage.TopologyView { return r.Snapshot().RedactedView() }
func (r *testSearchRouter) publish(next storage.Topology) {
	r.mu.Lock()
	r.top = next.Clone()
	subs := slices.Clone(r.subs)
	r.mu.Unlock()
	for _, fn := range subs {
		fn(next.Clone())
	}
}

func TestEmbeddedSearchDiskPersistenceBoundedEvictionAndHotSwapReindex(t *testing.T) {
	ctx := context.Background()
	dirA := filepath.Join(t.TempDir(), "search_a")

	emb1, err := engine.NewEmbeddedWithConfig(dirA, 3)
	if err != nil {
		t.Fatalf("NewEmbeddedWithConfig: %v", err)
	}
	if err := emb1.EnsureSchema(ctx, []string{"动画,番剧"}); err != nil {
		t.Fatal(err)
	}
	for _, d := range []search.Document{
		{Kind: "video", ID: "1", Title: "早期归档冷数据样本", PublishedAt: 100},
		{Kind: "video", ID: "2", Title: "春季新番剧导视", Tags: []string{"ACG"}, PublishedAt: 200},
		{Kind: "video", ID: "3", Title: "异构存储架构演进", PublishedAt: 300},
		{Kind: "video", ID: "4", Title: "分布式搜索引擎", PublishedAt: 400},
	} {
		if err := emb1.Upsert(ctx, d); err != nil {
			t.Fatalf("Upsert %s: %v", d.ID, err)
		}
	}
	if err := emb1.Close(ctx); err != nil {
		t.Fatalf("Close emb1: %v", err)
	}

	// Re-open from disk: oldest doc (ID=1) was evicted at maxDocs=3, while docs 2,3,4 + synonyms survive restart!
	emb2, err := engine.NewEmbeddedWithConfig(dirA, 3)
	if err != nil {
		t.Fatalf("Reopen NewEmbeddedWithConfig: %v", err)
	}
	defer func() { _ = emb2.Close(ctx) }()

	evictedRes, err := emb2.Search(ctx, search.Query{Keyword: "早期归档冷数据样本"})
	if err != nil || evictedRes.Total != 0 {
		t.Fatalf("expected oldest doc evicted under maxDocs=3, got total=%d err=%v", evictedRes.Total, err)
	}
	synRes, err := emb2.Search(ctx, search.Query{Keyword: "动画"})
	if err != nil || synRes.Total != 1 || synRes.Hits[0].ID != "2" {
		t.Fatalf("expected persisted synonym expansion '动画'->'番剧' to match doc 2 after restart, got %+v err=%v", synRes, err)
	}
	_ = emb2.Close(ctx)

	// Verify EpochPool Manager hot-swap automatically backfills active documents into new target store!
	dirB := filepath.Join(t.TempDir(), "search_b")
	router := &testSearchRouter{
		top: storage.Topology{
			ClusterMode: storage.ClusterSingleNode,
			Stores: map[string]storage.Endpoint{
				"s1": {ID: "s1", Driver: "embedded", Kind: storage.KindSearch, Locality: storage.LocalityEmbeddedLocal, Path: dirA},
				"s2": {ID: "s2", Driver: "embedded", Kind: storage.KindSearch, Locality: storage.LocalityEmbeddedLocal, Path: dirB},
			},
			Bindings: storage.Bindings{Search: "s1"},
		},
	}
	mgr := engine.NewManager(engine.Settings{}, nil, nil, router)
	if err := mgr.Open(ctx); err != nil {
		t.Fatalf("mgr.Open: %v", err)
	}
	defer func() { _ = mgr.Close(ctx) }()

	if err := mgr.Upsert(ctx, search.Document{Kind: "video", ID: "99", Title: "在线热切平滑重建测试", PublishedAt: 500}); err != nil {
		t.Fatalf("mgr.Upsert: %v", err)
	}

	// Swap RoleSearch from s1 -> s2 at runtime.
	nextTop := router.Snapshot()
	nextTop.Version = 2
	nextTop.Bindings.Search = "s2"
	router.publish(nextTop)

	resAfterSwap, err := mgr.Search(ctx, search.Query{Keyword: "在线热切平滑重建"})
	if err != nil || resAfterSwap.Total != 1 || resAfterSwap.Hits[0].ID != "99" {
		t.Fatalf("expected zero-downtime hot-swap backfill to preserve searchable docs in s2, got %+v err=%v", resAfterSwap, err)
	}
}
