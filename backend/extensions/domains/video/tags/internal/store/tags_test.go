package store

import (
	"errors"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func newTestTagsStore(t *testing.T) (*Tags, datastore.Store) {
	t.Helper()
	ds := datastoretest.NewStore(t, "domains.tags", Schema())
	return &Tags{Store: ds}, ds
}

func TestTagsCanonicalizeExpandAndBatchTerms(t *testing.T) {
	st, ds := newTestTagsStore(t)
	ctx := t.Context()

	tRoot, err := st.Create(ctx, api.CreateInput{
		DefaultLocale: "en",
		Names: []api.LocalizedName{
			{Locale: "en", PrimaryName: "Anime", Aliases: []string{"Animation"}},
			{Locale: "zh-Hans", PrimaryName: "动画"},
		},
		Now: 1000,
	})
	if err != nil {
		t.Fatalf("create root: %v", err)
	}
	tChild, err := st.Create(ctx, api.CreateInput{
		DefaultLocale: "en",
		Names:         []api.LocalizedName{{Locale: "en", PrimaryName: "Mecha"}},
		Now:           1001,
	})
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	tSyn1, err := st.Create(ctx, api.CreateInput{
		DefaultLocale: "ja",
		Names:         []api.LocalizedName{{Locale: "ja", PrimaryName: "アニメ", Aliases: []string{"動画アニメ"}}},
		Now:           1002,
	})
	if err != nil {
		t.Fatalf("create syn1: %v", err)
	}
	tSyn2, err := st.Create(ctx, api.CreateInput{
		DefaultLocale: "ko",
		Names:         []api.LocalizedName{{Locale: "ko", PrimaryName: "애니메이션"}},
		Now:           1003,
	})
	if err != nil {
		t.Fatalf("create syn2: %v", err)
	}

	// Build parent edge: tRoot -> tChild
	if _, err := st.AddParent(ctx, tChild.TagID, tRoot.TagID, 5, 5, 1004); err != nil {
		t.Fatalf("AddParent: %v", err)
	}

	// Chain merge: tSyn2 -> tSyn1 first, then tSyn1 -> tRoot!
	if _, err := st.MergeTag(ctx, tSyn2.TagID, tSyn1.TagID, 1005); err != nil {
		t.Fatalf("merge syn2->syn1: %v", err)
	}
	res, err := st.MergeTag(ctx, tSyn1.TagID, tRoot.TagID, 1006)
	if err != nil {
		t.Fatalf("merge syn1->root: %v", err)
	}
	if res.CanonicalTagID != tRoot.TagID || res.RepointedAliasCount != 1 {
		t.Fatalf("expected syn2 repointed onto root, got %+v", res)
	}

	// CanonicalizeIDs resolves synonyms and deduplicates
	canon, err := st.CanonicalizeIDs(ctx, []int64{tSyn2.TagID, tSyn1.TagID, tRoot.TagID, tChild.TagID})
	if err != nil {
		t.Fatalf("CanonicalizeIDs: %v", err)
	}
	if !slices.Equal(canon, []int64{tRoot.TagID, tChild.TagID}) {
		t.Fatalf("CanonicalizeIDs = %v, want [%d %d]", canon, tRoot.TagID, tChild.TagID)
	}

	// ExpandQueryIDs without children returns root + syn1 + syn2
	expNoChild, err := st.ExpandQueryIDs(ctx, []int64{tSyn2.TagID}, false)
	if err != nil {
		t.Fatalf("ExpandQueryIDs(false): %v", err)
	}
	wantNoChild := []int64{tRoot.TagID, tSyn1.TagID, tSyn2.TagID}
	slices.Sort(wantNoChild)
	if !slices.Equal(expNoChild, wantNoChild) {
		t.Fatalf("ExpandQueryIDs(false) = %v, want %v", expNoChild, wantNoChild)
	}

	// ExpandQueryIDs with children includes tChild too
	expWithChild, err := st.ExpandQueryIDs(ctx, []int64{tRoot.TagID}, true)
	if err != nil {
		t.Fatalf("ExpandQueryIDs(true): %v", err)
	}
	wantWithChild := []int64{tRoot.TagID, tChild.TagID, tSyn1.TagID, tSyn2.TagID}
	slices.Sort(wantWithChild)
	if !slices.Equal(expWithChild, wantWithChild) {
		t.Fatalf("ExpandQueryIDs(true) = %v, want %v", expWithChild, wantWithChild)
	}

	// BatchCardsLocalized projects canonical localized name + mergedIntoTagId
	cards, err := st.BatchCardsLocalized(ctx, []int64{tSyn1.TagID, tRoot.TagID}, []string{"zh-Hans"})
	if err != nil {
		t.Fatalf("BatchCardsLocalized: %v", err)
	}
	if c := cards[tSyn1.TagID]; c.CanonicalTagID != tRoot.TagID || c.MergedIntoTagID != tRoot.TagID || c.DisplayName != "动画" {
		t.Fatalf("unexpected resolved card for syn1: %+v", c)
	}

	// BatchTermsByIDs merges localized names & aliases across synonyms
	terms, err := st.BatchTermsByIDs(ctx, []int64{tRoot.TagID})
	if err != nil {
		t.Fatalf("BatchTermsByIDs: %v", err)
	}
	for _, wantTerm := range []string{"Anime", "Animation", "动画", "アニメ", "動画アニメ", "애니메이션"} {
		if !slices.Contains(terms[tRoot.TagID], wantTerm) {
			t.Fatalf("BatchTermsByIDs missing synonym term %q in %v", wantTerm, terms[tRoot.TagID])
		}
	}

	// Cycle-safety negative test on corrupted merge cycle in DB: CanonicalizeIDs terminates cleanly!
	if _, err := ds.Collection(collectionTags).UpdateOne(
		ctx,
		datastore.Eq("tagId", tRoot.TagID),
		datastore.NewMutation().Set("mergedIntoTagId", tSyn1.TagID),
		false,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CanonicalizeIDs(ctx, []int64{tRoot.TagID}); err != nil {
		t.Fatalf("CanonicalizeIDs must survive corrupted cycle, got %v", err)
	}
}

func TestTagsHierarchyCyclesDepthSubscriptionsAndWikiRevisions(t *testing.T) {
	st, _ := newTestTagsStore(t)
	ctx := t.Context()

	tA, _ := st.Create(ctx, api.CreateInput{DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "Art"}}, Now: 100})
	tB, _ := st.Create(ctx, api.CreateInput{DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "Illustration"}}, Now: 101})
	tC, _ := st.Create(ctx, api.CreateInput{DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "PixelArt"}}, Now: 102})
	tD, _ := st.Create(ctx, api.CreateInput{DefaultLocale: "en", Names: []api.LocalizedName{{Locale: "en", PrimaryName: "RetroPixel"}}, Now: 103})

	// Self-parent rejected
	if _, err := st.AddParent(ctx, tA.TagID, tA.TagID, 2, 5, 110); !errors.Is(err, api.ErrCycle) {
		t.Fatalf("expected ErrCycle for self-parent, got %v", err)
	}
	// A -> B -> C (depth 2) allowed
	if _, err := st.AddParent(ctx, tB.TagID, tA.TagID, 2, 5, 111); err != nil {
		t.Fatalf("A->B: %v", err)
	}
	if _, err := st.AddParent(ctx, tC.TagID, tB.TagID, 2, 5, 112); err != nil {
		t.Fatalf("B->C: %v", err)
	}
	// C -> A creates cycle -> ErrCycle
	if _, err := st.AddParent(ctx, tA.TagID, tC.TagID, 5, 5, 113); !errors.Is(err, api.ErrCycle) {
		t.Fatalf("expected ErrCycle for C->A, got %v", err)
	}
	// C -> D exceeds maxDepth=2 -> ErrDepthExceeded
	if _, err := st.AddParent(ctx, tD.TagID, tC.TagID, 2, 5, 114); !errors.Is(err, api.ErrDepthExceeded) {
		t.Fatalf("expected ErrDepthExceeded for depth 3, got %v", err)
	}

	// Subscriptions + Merge migration without double counting!
	// acct-1 subscribes to tA AND tD; acct-2 subscribes to tD.
	if cid, created, cnt, err := st.Subscribe(ctx, "acct-1", tA.TagID, 10, 200); err != nil || cid != tA.TagID || !created || cnt != 1 {
		t.Fatalf("sub acct-1->tA: cid=%d created=%v cnt=%d err=%v", cid, created, cnt, err)
	}
	// Idempotent duplicate subscribe
	if cid, created, cnt, err := st.Subscribe(ctx, "acct-1", tA.TagID, 10, 201); err != nil || cid != tA.TagID || created || cnt != 1 {
		t.Fatalf("idempotent sub acct-1->tA: cid=%d created=%v cnt=%d err=%v", cid, created, cnt, err)
	}
	if _, _, _, err := st.Subscribe(ctx, "acct-1", tD.TagID, 10, 202); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := st.Subscribe(ctx, "acct-2", tD.TagID, 10, 203); err != nil {
		t.Fatal(err)
	}

	// Merge tD -> tA: acct-1 already subscribed to tA (no duplicate!), acct-2 moved -> total subscriberCount on tA = 2!
	mRes, err := st.MergeTag(ctx, tD.TagID, tA.TagID, 210)
	if err != nil {
		t.Fatalf("MergeTag tD->tA: %v", err)
	}
	if mRes.MovedSubscribers != 1 {
		t.Fatalf("expected 1 moved subscriber (acct-2), got %+v", mRes)
	}
	afterA, err := st.GetByID(ctx, tA.TagID, nil)
	if err != nil || afterA.SubscriberCount != 2 {
		t.Fatalf("expected subscriberCount=2 on tA after merge, got %+v err=%v", afterA, err)
	}

	// Unsubscribe acct-2 via merged tag tD canonicalizes to tA and decrements to 1
	if cid, removed, cnt, err := st.Unsubscribe(ctx, "acct-2", tD.TagID, 220); err != nil || cid != tA.TagID || !removed || cnt != 1 {
		t.Fatalf("unsub via merged tag: cid=%d removed=%v cnt=%d err=%v", cid, removed, cnt, err)
	}

	// Export & Cleanup account subscriptions
	exported, err := st.ExportSubscribedTags(ctx, "acct-1")
	if err != nil || len(exported) != 1 || exported[0].Tag.TagID != tA.TagID {
		t.Fatalf("unexpected export: %+v err=%v", exported, err)
	}
	if err := st.CleanupAccountSubscriptions(ctx, "acct-1"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	afterCleanup, _ := st.GetByID(ctx, tA.TagID, nil)
	if afterCleanup.SubscriberCount != 0 {
		t.Fatalf("expected subscriberCount=0 after cleanup, got %d", afterCleanup.SubscriberCount)
	}

	// Wiki updates create sequential immutable revisions
	cover := "tag-cover-1"
	if _, rev1, err := st.UpdateWiki(ctx, api.UpdateWikiInput{
		TagID:           tA.TagID,
		WikiSummary:     map[string]string{"en": "Visual arts"},
		WikiSummarySet:  true,
		CoverKey:        &cover,
		EditorAccountID: "acct-1",
		EditComment:     "first",
		Now:             300,
	}); err != nil || rev1.RevisionNumber != 1 {
		t.Fatalf("wiki rev1: %+v err=%v", rev1, err)
	}
	if _, rev2, err := st.UpdateWiki(ctx, api.UpdateWikiInput{
		TagID:              tA.TagID,
		WikiDescription:    map[string]string{"en": "Long wiki body"},
		WikiDescriptionSet: true,
		EditorAccountID:    "acct-2",
		EditComment:        "second",
		Now:                301,
	}); err != nil || rev2.RevisionNumber != 2 {
		t.Fatalf("wiki rev2: %+v err=%v", rev2, err)
	}
	revs, total, err := st.ListWikiRevisions(ctx, tA.TagID, 1, 10)
	if err != nil || total != 2 || len(revs) != 2 || revs[0].RevisionNumber != 2 || revs[1].RevisionNumber != 1 {
		t.Fatalf("ListWikiRevisions: %+v total=%d err=%v", revs, total, err)
	}

	// SearchLocalTags skips merged tag tD and returns canonical tag tA
	searchItems, err := st.SearchLocalTags(ctx, content.SearchFallbackQuery{Keyword: "Art", Limit: 10})
	if err != nil || len(searchItems) == 0 || searchItems[0].Kind != "tag" {
		t.Fatalf("SearchLocalTags: %+v err=%v", searchItems, err)
	}
	for _, it := range searchItems {
		if it.ID == "4" {
			t.Fatalf("SearchLocalTags should exclude merged alias tag tD")
		}
	}
}
