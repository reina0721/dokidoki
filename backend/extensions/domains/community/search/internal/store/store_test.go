package store

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestSearchStoreCRUDHistoryAndHotBoardBulkWrite(t *testing.T) {
	ctx := context.Background()
	ds := datastoretest.NewStore(t, "domains.search", Schema())
	st := &SearchStore{Store: ds}
	now := time.Now().UTC().Truncate(time.Second).UnixMilli()

	// 1. Document upsert/list/get/delete.
	err := st.UpsertDocument(ctx, api.SearchDocument{
		ID:              "v-1",
		Kind:            "video",
		Title:           "Kira Video",
		NormalizedTitle: "kira video",
		Partition:       "anime",
		HasSubtitles:    true,
		DurationSeconds: 120,
		PublishedAt:     now,
		UpdatedAt:       now,
		Embedding:       []float32{0.1, 0.2},
	})
	if err != nil {
		t.Fatalf("UpsertDocument: %v", err)
	}
	doc, ok, err := st.GetDocument(ctx, "video", "v-1")
	if err != nil || !ok || doc.Title != "Kira Video" {
		t.Fatalf("GetDocument: ok=%v doc=%+v err=%v", ok, doc, err)
	}
	listed, err := st.ListDocuments(ctx, api.DocumentFilter{
		Kinds:         []string{"video"},
		Partition:     "anime",
		RequireVector: true,
		Limit:         10,
	})
	if err != nil || len(listed) != 1 || listed[0].ID != "v-1" {
		t.Fatalf("ListDocuments: got=%+v err=%v", listed, err)
	}

	// 2. Synonyms atomic replacement inside WithinTx.
	syns, err := st.ReplaceSynonyms(ctx, []api.SynonymGroup{
		{Terms: []string{"anime", "animation"}, Enabled: true},
	}, now)
	if err != nil || len(syns) != 1 {
		t.Fatalf("ReplaceSynonyms: got=%+v err=%v", syns, err)
	}
	loadedSyns, err := st.ListSynonyms(ctx, true)
	if err != nil || len(loadedSyns) != 1 {
		t.Fatalf("ListSynonyms: got=%+v err=%v", loadedSyns, err)
	}

	// 3. History upsert + increment + overflow trim.
	h1, err := st.UpsertHistory(ctx, "acc-1", "Kira", "kira", 2, now)
	if err != nil || h1.SearchCount != 1 {
		t.Fatalf("UpsertHistory(1): got=%+v err=%v", h1, err)
	}
	h1Again, err := st.UpsertHistory(ctx, "acc-1", "Kira", "kira", 2, now+10)
	if err != nil || h1Again.SearchCount != 2 || h1Again.TermID != h1.TermID {
		t.Fatalf("UpsertHistory(repeat): got=%+v err=%v", h1Again, err)
	}
	if _, err := st.UpsertHistory(ctx, "acc-1", "Doki", "doki", 2, now+20); err != nil {
		t.Fatalf("UpsertHistory(2): %v", err)
	}
	if _, err := st.UpsertHistory(ctx, "acc-1", "Music", "music", 2, now+30); err != nil {
		t.Fatalf("UpsertHistory(3): %v", err)
	}
	hist, err := st.ListHistory(ctx, "acc-1", 10)
	if err != nil || len(hist) != 2 || hist[0].NormalizedQuery != "music" {
		t.Fatalf("ListHistory after trim: got=%+v err=%v", hist, err)
	}

	// 4. Hot events deduplication + ReplaceComputedHotBoard BulkWrite + pruning.
	inserted, err := st.RecordHotEvent(ctx, api.HotEvent{Query: "Kira", ActorKey: "acct:acc-1", CreatedAt: now})
	if err != nil || !inserted {
		t.Fatalf("RecordHotEvent(1): inserted=%v err=%v", inserted, err)
	}
	dup, err := st.RecordHotEvent(ctx, api.HotEvent{Query: "Kira", ActorKey: "acct:acc-1", CreatedAt: now})
	if err != nil || dup {
		t.Fatalf("RecordHotEvent(dup): inserted=%v err=%v", dup, err)
	}

	if err := st.ReplaceComputedHotBoard(ctx, []api.HotTerm{
		{NormalizedQuery: "kira", DisplayQuery: "Kira", Score: 10, UniqueActors: 5},
		{NormalizedQuery: "stale", DisplayQuery: "Stale", Score: 3, UniqueActors: 1},
	}, now); err != nil {
		t.Fatalf("ReplaceComputedHotBoard(1): %v", err)
	}
	pinned := true
	if _, err := st.ApplyHotTermMutations(ctx, []api.HotTermMutation{
		{Query: "Pinned", Pinned: &pinned, PinOrder: new(int)},
	}, now); err != nil {
		t.Fatalf("ApplyHotTermMutations: %v", err)
	}
	if err := st.ReplaceComputedHotBoard(ctx, []api.HotTerm{
		{NormalizedQuery: "kira", DisplayQuery: "Kira", Score: 20, UniqueActors: 8},
	}, now+100); err != nil {
		t.Fatalf("ReplaceComputedHotBoard(2): %v", err)
	}
	board, err := st.ListHotBoard(ctx, false, 10)
	if err != nil || len(board) != 2 || board[0].NormalizedQuery != "pinned" || board[1].NormalizedQuery != "kira" {
		t.Fatalf("ListHotBoard after prune: got=%+v err=%v", board, err)
	}

	// 5. Cleanup removes user history and hot events.
	if err := st.CleanupAccountData(ctx, "acc-1"); err != nil {
		t.Fatalf("CleanupAccountData: %v", err)
	}
	histAfter, err := st.ListHistory(ctx, "acc-1", 10)
	if err != nil || len(histAfter) != 0 {
		t.Fatalf("ListHistory after cleanup: got=%+v err=%v", histAfter, err)
	}
}
