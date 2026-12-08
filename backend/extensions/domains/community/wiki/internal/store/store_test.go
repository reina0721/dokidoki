package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type spyCacheNamespace struct {
	mu      sync.Mutex
	items   map[string]hotcache.Entry
	gets    int
	hits    int
	sets    int
	deletes int
}

func newSpyCacheNamespace() *spyCacheNamespace {
	return &spyCacheNamespace{items: map[string]hotcache.Entry{}}
}

func (n *spyCacheNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	if v, ok := n.Get(ctx, key); ok {
		return v, nil
	}
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}
	n.Set(ctx, key, e)
	return e.Value, nil
}

func (n *spyCacheNamespace) Get(_ context.Context, key string) (any, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.gets++
	e, ok := n.items[key]
	if ok {
		n.hits++
		return e.Value, true
	}
	return nil, false
}

func (n *spyCacheNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sets++
	n.items[key] = entry
}

func (n *spyCacheNamespace) Delete(key string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.deletes++
	delete(n.items, key)
}

func (n *spyCacheNamespace) Purge() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.items = map[string]hotcache.Entry{}
}

type spyCacheFactory struct {
	spec hotcache.Spec
	ns   *spyCacheNamespace
}

func (f *spyCacheFactory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	f.spec = spec
	return f.ns, nil
}

type stubAssetRefs struct {
	mu       sync.Mutex
	attached []string
	failKey  string
}

func (s *stubAssetRefs) Attach(_ context.Context, owner, purpose, entity, slot, name string) error {
	if s.failKey != "" && name == s.failKey {
		return errors.New("asset ownership mismatch")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attached = append(s.attached, owner+"|"+purpose+"|"+entity+"|"+slot+"|"+name)
	return nil
}

func (s *stubAssetRefs) Mark(context.Context, string, string) error { return nil }
func (s *stubAssetRefs) Detach(context.Context, string, string, string, string) error {
	return nil
}

func newTestStore(t *testing.T, refs AssetReferences) (context.Context, *WikiStore, *spyCacheNamespace) {
	t.Helper()
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.wiki", Schema())
	ns := newSpyCacheNamespace()
	factory := &spyCacheFactory{ns: ns}
	st := &WikiStore{
		Store:      ds,
		References: refs,
	}
	if err := st.InitCache(factory); err != nil {
		t.Fatalf("InitCache: %v", err)
	}
	if factory.spec.Name != "wiki-glossary" {
		t.Fatalf("cache namespace = %q, want wiki-glossary", factory.spec.Name)
	}
	return ctx, st, ns
}

func TestStoreEntryProposalMergeConflictRollbackAndCachedGlossary(t *testing.T) {
	refs := &stubAssetRefs{failKey: "stolen/image.png"}
	ctx, st, cacheNS := newTestStore(t, refs)
	t0 := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC).UnixMilli()

	// Asset ownership mismatch aborts the CreateEntry transaction cleanly.
	_, err := st.CreateEntry(ctx, api.CreateEntryInput{
		Slug:             "aborted-entry",
		Title:            "Aborted",
		BodyMarkdown:     "Body",
		BodyHTML:         "<p>Body</p>",
		CoverKey:         "stolen/image.png",
		CreatorAccountID: "u-1",
		CreatorUID:       101,
		Now:              t0,
	})
	if !errors.Is(err, api.ErrAssetOwnershipMismatch) {
		t.Fatalf("expected ErrAssetOwnershipMismatch, got %v", err)
	}
	if _, err := st.GetEntryByRef(ctx, "aborted-entry"); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("aborted entry should not persist after tx rollback: %v", err)
	}

	// Create valid entry + initial revision #1 atomically.
	entry, err := st.CreateEntry(ctx, api.CreateEntryInput{
		Slug:             "amv-guide",
		Title:            "AMV Guide",
		Aliases:          []string{"amv", "anime music video"},
		Summary:          "Intro to AMV editing.",
		BodyMarkdown:     "# AMV\n\nVersion 1 body.",
		BodyHTML:         "<h1 id=\"amv\">AMV</h1><p>Version 1 body.</p>",
		TOC:              []api.TOCItem{{ID: "amv", Level: 1, Text: "AMV"}},
		CoverKey:         "uploads/wiki-image/cover.webp",
		ImageKeys:        []string{"uploads/wiki-image/inline1.webp"},
		TagIDs:           []int64{10, 20},
		Category:         "editing",
		CreatorAccountID: "u-1",
		CreatorUID:       101,
		ChangeSummary:    "initial",
		Now:              t0,
	})
	if err != nil {
		t.Fatalf("CreateEntry: %v", err)
	}
	if entry.CurrentRevision != 1 || entry.Status != api.StatusPublished {
		t.Fatalf("unexpected entry: %+v", entry)
	}

	// Duplicate slug fails with ErrSlugExists.
	if _, err := st.CreateEntry(ctx, api.CreateEntryInput{
		Slug:             "amv-guide",
		Title:            "Dup",
		BodyMarkdown:     "Dup",
		BodyHTML:         "<p>Dup</p>",
		CreatorAccountID: "u-2",
		CreatorUID:       102,
		Now:              t0 + 1000,
	}); !errors.Is(err, api.ErrSlugExists) {
		t.Fatalf("duplicate slug err = %v, want ErrSlugExists", err)
	}

	// GetEntryByRef resolves by both entryId and slug.
	byID, err := st.GetEntryByRef(ctx, entry.EntryID)
	if err != nil || byID.Slug != "amv-guide" {
		t.Fatalf("GetEntryByRef(id): %+v err=%v", byID, err)
	}
	bySlug, err := st.GetEntryByRef(ctx, "AMV-GUIDE")
	if err != nil || bySlug.EntryID != entry.EntryID {
		t.Fatalf("GetEntryByRef(slug): %+v err=%v", bySlug, err)
	}

	// BatchGlossary resolves by entryId, slug, AND normalized alias; second call hits L1 hotcache!
	cards1, err := st.BatchGlossary(ctx, []string{entry.EntryID, "amv-guide", "AMV", "missing-term"})
	if err != nil {
		t.Fatalf("BatchGlossary #1: %v", err)
	}
	if len(cards1) != 3 {
		t.Fatalf("expected 3 matched glossary cards, got %+v", cards1)
	}
	if cards1["AMV"].EntryID != entry.EntryID || cards1["AMV"].CanonicalPath != "/wiki/amv-guide" || cards1["AMV"].Locked {
		t.Fatalf("unexpected glossary card: %+v", cards1["AMV"])
	}
	hitsBefore := cacheNS.hits
	cards2, err := st.BatchGlossary(ctx, []string{"AMV", "amv-guide"})
	if err != nil || len(cards2) != 2 {
		t.Fatalf("BatchGlossary #2: %+v err=%v", cards2, err)
	}
	if cacheNS.hits < hitsBefore+2 {
		t.Fatalf("expected hotcache hits to increment by >=2, before=%d after=%d", hitsBefore, cacheNS.hits)
	}

	// Create two competing proposals based on rev #1 and enforce maxPendingPerUser.
	p1, err := st.CreateProposal(ctx, api.CreateProposalInput{
		EntryID:              entry.EntryID,
		BaseRevision:         1,
		ProposerAccountID:    "u-2",
		ProposerUID:          102,
		ProposedTitle:        "AMV Guide v2",
		ProposedSummary:      "Updated AMV summary.",
		ProposedAliases:      []string{"amv", "mad"},
		ProposedBodyMarkdown: "# AMV\n\nVersion 2 body.",
		ProposedTagIDs:       []int64{10, 30},
		ChangeSummary:        "expand section",
		MaxPendingPerUser:    2,
		Now:                  t0 + 2000,
	})
	if err != nil {
		t.Fatalf("CreateProposal p1: %v", err)
	}
	p2, err := st.CreateProposal(ctx, api.CreateProposalInput{
		EntryID:              entry.EntryID,
		BaseRevision:         1,
		ProposerAccountID:    "u-2",
		ProposerUID:          102,
		ProposedTitle:        "AMV Guide v3",
		ProposedSummary:      "Competing v3 summary.",
		ProposedAliases:      []string{"amv", "amv-v3"},
		ProposedBodyMarkdown: "# AMV\n\nVersion 3 competing body.",
		ProposedTagIDs:       []int64{10},
		ChangeSummary:        "competing rewrite",
		MaxPendingPerUser:    2,
		Now:                  t0 + 3000,
	})
	if err != nil {
		t.Fatalf("CreateProposal p2: %v", err)
	}
	if _, err := st.CreateProposal(ctx, api.CreateProposalInput{
		EntryID:              entry.EntryID,
		BaseRevision:         1,
		ProposerAccountID:    "u-2",
		ProposerUID:          102,
		ProposedTitle:        "Overflow",
		ProposedBodyMarkdown: "Overflow",
		MaxPendingPerUser:    2,
		Now:                  t0 + 4000,
	}); !errors.Is(err, api.ErrTooManyPendingProposals) {
		t.Fatalf("expected ErrTooManyPendingProposals, got %v", err)
	}

	// Approve p1 -> advances entry to rev #2 and invalidates L1 cache (old + new aliases).
	approvedP1, entryV2, rev2, err := st.ApproveProposal(ctx, api.ApproveProposalInput{
		ProposalID:        p1.ProposalID,
		ReviewerAccountID: "mod-1",
		ReviewNote:        "looks good",
		RenderedBodyHTML:  "<h1 id=\"amv\">AMV</h1><p>Version 2 body.</p>",
		RenderedTOC:       []api.TOCItem{{ID: "amv", Level: 1, Text: "AMV"}},
		RenderedImageKeys: []string{"uploads/wiki-image/inline1.webp"},
		Now:               t0 + 5000,
	})
	if err != nil {
		t.Fatalf("ApproveProposal p1: %v", err)
	}
	if approvedP1.Status != api.ProposalStatusApproved || approvedP1.MergedRevision != 2 || entryV2.CurrentRevision != 2 || rev2.RevisionNumber != 2 || rev2.ProposalID != p1.ProposalID || rev2.ReviewerAccountID != "mod-1" {
		t.Fatalf("unexpected approve result: prop=%+v entry=%+v rev=%+v", approvedP1, entryV2, rev2)
	}

	// Cache was invalidated: new alias "mad" resolves, old removed alias "anime music video" does not, title is updated!
	cardsAfterMerge, err := st.BatchGlossary(ctx, []string{"amv", "mad", "anime music video"})
	if err != nil {
		t.Fatalf("BatchGlossary after merge: %v", err)
	}
	if cardsAfterMerge["amv"].Title != "AMV Guide v2" || cardsAfterMerge["mad"].EntryID != entry.EntryID {
		t.Fatalf("glossary cache not refreshed after merge: %+v", cardsAfterMerge)
	}
	if _, stillOld := cardsAfterMerge["anime music video"]; stillOld {
		t.Fatalf("removed alias should no longer resolve after merge: %+v", cardsAfterMerge)
	}

	// Approving stale p2 (baseRevision=1 while currentRevision=2) without forceMerge -> ErrRevisionConflict!
	if _, _, _, err := st.ApproveProposal(ctx, api.ApproveProposalInput{
		ProposalID:        p2.ProposalID,
		ReviewerAccountID: "mod-1",
		ForceMerge:        false,
		RenderedBodyHTML:  "<p>v3</p>",
		Now:               t0 + 6000,
	}); !errors.Is(err, api.ErrRevisionConflict) {
		t.Fatalf("expected ErrRevisionConflict on stale merge, got %v", err)
	}

	// Approving stale p2 with forceMerge=true -> succeeds as rev #3!
	_, entryV3, rev3, err := st.ApproveProposal(ctx, api.ApproveProposalInput{
		ProposalID:        p2.ProposalID,
		ReviewerAccountID: "mod-1",
		ForceMerge:        true,
		RenderedBodyHTML:  "<p>Version 3 competing body.</p>",
		Now:               t0 + 7000,
	})
	if err != nil || entryV3.CurrentRevision != 3 || rev3.RevisionNumber != 3 {
		t.Fatalf("forceMerge approve failed: entry=%+v rev=%+v err=%v", entryV3, rev3, err)
	}

	// Append-only rollback to rev #1 creates rev #4 restoring exact rev #1 content while keeping revs 1..3 intact!
	rolledEntry, rev4, err := st.RollbackEntry(ctx, api.RollbackEntryInput{
		EntryRef:       "amv-guide",
		TargetRevision: 1,
		ActorAccountID: "mod-1",
		ActorUID:       900,
		Reason:         "revert vandalism",
		Now:            t0 + 8000,
	})
	if err != nil {
		t.Fatalf("RollbackEntry: %v", err)
	}
	if rolledEntry.CurrentRevision != 4 || rolledEntry.Title != "AMV Guide" || rolledEntry.BodyMarkdown != "# AMV\n\nVersion 1 body." {
		t.Fatalf("unexpected rolled entry: %+v", rolledEntry)
	}
	if rev4.RevisionNumber != 4 || rev4.RollbackFromRevision != 1 || rev4.ChangeSummary != "revert vandalism" {
		t.Fatalf("unexpected rollback revision: %+v", rev4)
	}
	revs, totalRevs, err := st.ListRevisions(ctx, entry.EntryID, 1, 10)
	if err != nil || totalRevs != 4 || len(revs) != 4 || revs[0].RevisionNumber != 4 || revs[3].RevisionNumber != 1 {
		t.Fatalf("revisions must remain append-only (4 total): total=%d revs=%+v err=%v", totalRevs, revs, err)
	}

	// Lock & unlock invalidate glossary L1 cache immediately.
	lockedEntry, err := st.SetEntryLock(ctx, api.SetLockInput{
		EntryRef:       entry.EntryID,
		Locked:         true,
		LockReason:     "edit war",
		ActorAccountID: "mod-1",
		Now:            t0 + 9000,
	})
	if err != nil || !lockedEntry.Locked || lockedEntry.LockReason != "edit war" {
		t.Fatalf("SetEntryLock(true): %+v err=%v", lockedEntry, err)
	}
	cardsLocked, err := st.BatchGlossary(ctx, []string{"amv-guide"})
	if err != nil || !cardsLocked["amv-guide"].Locked {
		t.Fatalf("glossary cache should reflect locked=true: %+v err=%v", cardsLocked, err)
	}

	// AssetReader emits cover and inline image fingerprints.
	var uses []media.Use
	if err := (AssetReader{Store: st.Store}).AssetUses(ctx, 50, func(page media.Page) error {
		uses = append(uses, page.Uses...)
		return nil
	}); err != nil {
		t.Fatalf("AssetUses: %v", err)
	}
	if len(uses) != 2 {
		t.Fatalf("expected 2 asset uses (cover + inline), got %+v", uses)
	}
}
