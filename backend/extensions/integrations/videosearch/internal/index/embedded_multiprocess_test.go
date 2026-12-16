package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/index"
)

func mustJSONText(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return raw
}

func TestEmbeddedVideoIndexMultiInstanceCompactionAndZeroLoss(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	// Simulate async-worker, server, and dokidoki-ops sharing the same DATA_DIR/search directory.
	workerIdx, err := index.NewEmbeddedVideoIndexWithConfig(dir, 5000)
	if err != nil {
		t.Fatalf("open workerIdx: %v", err)
	}
	defer func() { _ = workerIdx.Close(ctx) }()

	serverIdx, err := index.NewEmbeddedVideoIndexWithConfig(dir, 5000)
	if err != nil {
		t.Fatalf("open serverIdx: %v", err)
	}
	defer func() { _ = serverIdx.Close(ctx) }()

	workerWriter := workerIdx.ProjectionWriter()
	serverReader := serverIdx.CandidateReader()

	// 1. Worker publishes initial batch; server must observe immediately via incremental journal tailing.
	if err := workerWriter.Publish(ctx, api.Projection{
		VideoID:     10001,
		Title:       mustJSONText(t, "跨进程实时检索首帧"),
		Description: mustJSONText(t, "worker 写入后 server 零重启可见"),
		Tags:        mustJSONText(t, []string{"多进程", "实时"}),
	}); err != nil {
		t.Fatalf("worker publish 10001: %v", err)
	}

	got, err := serverReader.Candidates(ctx, api.Query{Keyword: "跨进程实时检索首帧"})
	if err != nil || len(got.IDs) != 1 || got.IDs[0] != 10001 {
		t.Fatalf("server failed to observe live journal append: got=%+v err=%v", got, err)
	}

	// 2. Short-lived CLI/ops process opens, publishes a document, and calls Close() (which compacts).
	opsIdx, err := index.NewEmbeddedVideoIndexWithConfig(dir, 5000)
	if err != nil {
		t.Fatalf("open opsIdx: %v", err)
	}
	if err := opsIdx.ProjectionWriter().Publish(ctx, api.Projection{
		VideoID:     20002,
		Title:       mustJSONText(t, "运维工具补录索引视频"),
		Description: mustJSONText(t, "Close 压缩不得覆盖兄弟进程文档"),
		Tags:        mustJSONText(t, []string{"运维"}),
	}); err != nil {
		t.Fatalf("ops publish 20002: %v", err)
	}
	if err := opsIdx.Close(ctx); err != nil {
		t.Fatalf("ops Close: %v", err)
	}

	// 3. Worker now publishes >1024 documents to force automatic journal compaction + inode rotation.
	for i := 1; i <= 1060; i++ {
		if err := workerWriter.Publish(ctx, api.Projection{
			VideoID:     int64(30000 + i),
			Title:       mustJSONText(t, fmt.Sprintf("批量压测稿件 %d", i)),
			Description: mustJSONText(t, "用于验证跨千次日志轮转与快照原子替换"),
			Tags:        mustJSONText(t, []string{"批量", "压测"}),
		}); err != nil {
			t.Fatalf("worker bulk publish %d: %v", i, err)
		}
	}

	// 4. Both the early worker doc (10001), the ops doc (20002), and post-compaction docs (31060) MUST remain searchable in serverIdx AND on fresh reopen.
	for _, tc := range []struct {
		kw     string
		wantID int64
	}{
		{"跨进程实时检索首帧", 10001},
		{"运维工具补录索引视频", 20002},
		{"批量压测稿件 1060", 31060},
	} {
		cands, err := serverReader.Candidates(ctx, api.Query{Keyword: tc.kw})
		if err != nil || len(cands.IDs) == 0 || cands.IDs[0] != tc.wantID {
			t.Fatalf("serverReader query %q after compaction = %+v err=%v, want first ID %d", tc.kw, cands, err, tc.wantID)
		}
	}

	reopened, err := index.NewEmbeddedVideoIndexWithConfig(dir, 5000)
	if err != nil {
		t.Fatalf("reopen index: %v", err)
	}
	defer func() { _ = reopened.Close(ctx) }()
	for _, tc := range []struct {
		kw     string
		wantID int64
	}{
		{"跨进程实时检索首帧", 10001},
		{"运维工具补录索引视频", 20002},
		{"批量压测稿件 1060", 31060},
	} {
		cands, err := reopened.CandidateReader().Candidates(ctx, api.Query{Keyword: tc.kw})
		if err != nil || len(cands.IDs) == 0 || cands.IDs[0] != tc.wantID {
			t.Fatalf("reopened query %q = %+v err=%v, want first ID %d", tc.kw, cands, err, tc.wantID)
		}
	}
}

func TestEmbeddedVideoIndexQueryAvoidsPerDocStringConcatAllocs(t *testing.T) {
	ctx := context.Background()
	mem := index.NewEmbeddedVideoIndex()
	writer := mem.ProjectionWriter()
	reader := mem.CandidateReader()

	for i := 1; i <= 2000; i++ {
		if err := writer.Publish(ctx, api.Projection{
			VideoID:     int64(i),
			Title:       mustJSONText(t, fmt.Sprintf("高性能零拼接测试视频标题编号 %d", i)),
			Description: mustJSONText(t, "这是一段较长的视频简介文本用于检验查询路径不会在每次检索时重新拼接全表字符串"),
			Tags:        mustJSONText(t, []string{"性能", "内存", "索引"}),
		}); err != nil {
			t.Fatalf("publish %d: %v", i, err)
		}
	}

	allocs := testing.AllocsPerRun(20, func() {
		res, err := reader.Candidates(ctx, api.Query{Keyword: "不存在的冷门词条xyz"})
		if err != nil || len(res.IDs) != 0 {
			t.Fatalf("unexpected miss result: %+v err=%v", res, err)
		}
	})
	// Scanning 2,000 docs must only allocate the tokenized query terms + empty result slice (< 15 allocs),
	// not O(N) per-document string concatenations (>= 2,000 allocs).
	if allocs > 25 {
		t.Fatalf("expected O(1) query allocations across 2,000 docs, got %.1f allocs/query", allocs)
	}
}
