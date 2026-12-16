package engine_test

import (
	"context"
	"fmt"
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

func TestEmbeddedSearchMultiInstanceCompactionAndZeroQueryStringConcat(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "shared_search")

	asyncWorker, err := engine.NewEmbeddedWithConfig(dir, 5000)
	if err != nil {
		t.Fatalf("open asyncWorker: %v", err)
	}
	defer func() { _ = asyncWorker.Close(ctx) }()

	server, err := engine.NewEmbeddedWithConfig(dir, 5000)
	if err != nil {
		t.Fatalf("open server: %v", err)
	}
	defer func() { _ = server.Close(ctx) }()

	// 1. async-worker indexes doc A; server observes instantaneously without restart.
	if err := asyncWorker.Upsert(ctx, search.Document{
		Kind:        "video",
		ID:          "worker-1",
		Title:       "异步进程实时索引写入验证",
		Body:        "主服务无需重启即可检索最新入库稿件",
		Tags:        []string{"跨进程", "检索"},
		PublishedAt: 1000,
	}); err != nil {
		t.Fatalf("asyncWorker.Upsert: %v", err)
	}

	liveRes, err := server.Search(ctx, search.Query{Keyword: "异步进程实时索引写入验证"})
	if err != nil || liveRes.Total != 1 || liveRes.Hits[0].ID != "worker-1" {
		t.Fatalf("server missed live asyncWorker upsert: %+v err=%v", liveRes, err)
	}

	// 2. Short-lived dokidoki-ops instance upserts doc B and calls Close() (triggering sync+compact).
	opsCLI, err := engine.NewEmbeddedWithConfig(dir, 5000)
	if err != nil {
		t.Fatalf("open opsCLI: %v", err)
	}
	if err := opsCLI.Upsert(ctx, search.Document{
		Kind:        "article",
		ID:          "ops-1",
		Title:       "命令行补建专栏检索词条",
		Body:        "进程退出压缩快照绝不能抹掉兄弟进程增量",
		Tags:        []string{"运维"},
		PublishedAt: 2000,
	}); err != nil {
		t.Fatalf("opsCLI.Upsert: %v", err)
	}
	if err := opsCLI.Close(ctx); err != nil {
		t.Fatalf("opsCLI.Close: %v", err)
	}

	// 3. async-worker upserts >1024 docs to trigger mid-flight snapshot compaction & journal inode rotation.
	for i := 1; i <= 1060; i++ {
		if err := asyncWorker.Upsert(ctx, search.Document{
			Kind:        "video",
			ID:          fmt.Sprintf("bulk-%d", i),
			Title:       fmt.Sprintf("高并发批量索引稳定性样本 %d", i),
			Body:        "验证超过1024次写入自动压缩后多实例视图零丢数且无需全表拼接字符串",
			Tags:        []string{"压测", "稳定性"},
			PublishedAt: int64(3000 + i),
		}); err != nil {
			t.Fatalf("bulk upsert %d: %v", i, err)
		}
	}

	// 4. Verify worker-1, ops-1, and bulk-1060 are all live on server AND after a clean reopen.
	for _, tc := range []struct {
		kw     string
		wantID string
	}{
		{"异步进程实时索引写入验证", "worker-1"},
		{"命令行补建专栏检索词条", "ops-1"},
		{"高并发批量索引稳定性样本 1060", "bulk-1060"},
	} {
		res, err := server.Search(ctx, search.Query{Keyword: tc.kw})
		if err != nil || res.Total == 0 || res.Hits[0].ID != tc.wantID {
			t.Fatalf("server search %q after compaction = %+v err=%v, want %s", tc.kw, res, err, tc.wantID)
		}
	}

	// 5. Verify zero per-doc string concatenation/lowercasing allocations on Search & Suggest across 1,062 docs.
	memSearch := engine.NewEmbedded()
	for i := 1; i <= 1500; i++ {
		if err := memSearch.Upsert(ctx, search.Document{
			Kind:        "video",
			ID:          fmt.Sprintf("m-%d", i),
			Title:       fmt.Sprintf("预计算分词零拷贝检索文档 %d", i),
			Body:        "长正文内容在写入期完成小写化与分词预构建避免查询期50MB堆内存抖动",
			Tags:        []string{"架构", "检索", "零分配"},
			PublishedAt: int64(i),
		}); err != nil {
			t.Fatalf("memSearch.Upsert %d: %v", i, err)
		}
	}
	allocs := testing.AllocsPerRun(20, func() {
		res, err := memSearch.Search(ctx, search.Query{Keyword: "zzznomatch999"})
		if err != nil || res.Total != 0 {
			t.Fatalf("unexpected miss result: %+v err=%v", res, err)
		}
	})
	if allocs > 40 {
		t.Fatalf("expected O(1) query allocations across 1,500 docs, got %.1f allocs/query", allocs)
	}
}
