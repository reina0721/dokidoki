package store

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type spyAssetRefs struct {
	mu       sync.Mutex
	attached []string
	marked   []string
	detached []string
}

func (s *spyAssetRefs) Attach(_ context.Context, owner, purpose, entity, slot, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attached = append(s.attached, owner+"|"+purpose+"|"+entity+"|"+slot+"|"+name)
	return nil
}

func (s *spyAssetRefs) Mark(_ context.Context, entity, stage string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.marked = append(s.marked, entity+"|"+stage)
	return nil
}

func (s *spyAssetRefs) Detach(_ context.Context, owner, purpose, entity, slot string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detached = append(s.detached, owner+"|"+purpose+"|"+entity+"|"+slot)
	return nil
}

func TestArticleStoreFullLifecycle(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.articles", Schema())

	refs := &spyAssetRefs{}
	st := &ArticleStore{
		Store:      ds,
		References: refs,
	}
	proc := richtext.New()
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC).UnixMilli()

	// 1. Create article (rev 1) with cover + inline image.
	parsed1, err := proc.Process(richtext.Input{
		Format:   api.FormatMarkdown,
		Markdown: "# Chapter One\n\nFirst paragraph with teh typo.\n\n![chart](article-img-1)",
	})
	if err != nil {
		t.Fatal(err)
	}
	art, err := st.CreateArticle(ctx, api.CreateArticleInput{
		AuthorAccountID:    "author-1",
		AuthorUID:          101,
		Title:              "Deep Architecture Guide",
		Summary:            "Initial summary",
		Cover:              "article-cover-1",
		Format:             parsed1.Format,
		Markdown:           parsed1.Markdown,
		ASTBlocks:          parsed1.ASTBlocks,
		SanitizedHTML:      parsed1.SanitizedHTML,
		WordCount:          parsed1.WordCount,
		ReadingTimeSeconds: parsed1.ReadingTimeSeconds,
		TOC:                parsed1.TOC,
		Paragraphs:         parsed1.Paragraphs,
		EmbeddedRefs:       parsed1.EmbeddedRefs,
		ImageKeys:          parsed1.ImageKeys,
		Tags:               []string{"go", "architecture"},
		Visibility:         api.VisibilityPublic,
		Status:             api.StatusPending,
		AgeRating:          "all",
		CommentPolicy:      api.CommentPolicy{Mode: api.CommentPolicyOpen},
		ChangeSummary:      "initial draft",
		Now:                now,
	})
	if err != nil {
		t.Fatalf("CreateArticle: %v", err)
	}
	if art.CurrentRevision != 1 || art.ArticleID == "" {
		t.Fatalf("unexpected created article: %+v", art)
	}
	if len(refs.attached) < 2 {
		t.Fatalf("expected cover + inline image attached, got %+v", refs.attached)
	}

	// Verify revision #1 persisted.
	rev1, err := st.GetRevision(ctx, art.ArticleID, 1)
	if err != nil || rev1.RevisionNumber != 1 || rev1.Title != "Deep Architecture Guide" {
		t.Fatalf("GetRevision(1): rev=%+v err=%v", rev1, err)
	}

	// 2. Admin pending list & approval.
	pending, totalPending, err := st.ListPendingArticles(ctx, 1, 10)
	if err != nil || totalPending != 1 || len(pending) != 1 {
		t.Fatalf("ListPendingArticles: total=%d len=%d err=%v", totalPending, len(pending), err)
	}
	youthTrue := true
	approved, err := st.ApproveArticle(ctx, art.ArticleID, &youthTrue, "admin-1", now+1000)
	if err != nil || approved.Status != api.StatusPublished || !approved.YouthPoolApproved {
		t.Fatalf("ApproveArticle: %+v err=%v", approved, err)
	}
	if _, err := st.ApproveArticle(ctx, art.ArticleID, nil, "admin-1", now+2000); !errors.Is(err, api.ErrAlreadyPublished) {
		t.Fatalf("expected ErrAlreadyPublished, got %v", err)
	}

	// 3. Reader submits errata -> Author accepts with applied replacement -> records rev #2 with errataId.
	errata, err := st.CreateErrata(ctx, api.CreateErrataInput{
		ArticleID:         art.ArticleID,
		RevisionNumber:    1,
		ProposerAccountID: "reader-2",
		ProposerUID:       202,
		ParagraphHash:     art.Paragraphs[0].Hash,
		OriginalExcerpt:   "teh",
		SuggestedExcerpt:  "the",
		Reason:            "Fix typo",
		Now:               now + 3000,
	})
	if err != nil {
		t.Fatalf("CreateErrata: %v", err)
	}
	applied, err := proc.ApplyErrata(approved.Format, approved.Markdown, approved.ASTBlocks, errata.ParagraphHash, errata.OriginalExcerpt, errata.SuggestedExcerpt)
	if err != nil {
		t.Fatalf("ApplyErrata: %v", err)
	}
	acceptedErrata, updatedArt, rev2, err := st.AcceptErrata(ctx, api.AcceptErrataInput{
		ArticleID:        art.ArticleID,
		ErrataID:         errata.ErrataID,
		ActorAccountID:   "author-1",
		ReviewNote:       "Thanks!",
		ChangeSummary:    "Applied reader errata",
		ApplyReplacement: true,
		NewFormat:        applied.Format,
		NewMarkdown:      applied.Markdown,
		NewASTBlocks:     applied.ASTBlocks,
		NewSanitizedHTML: applied.SanitizedHTML,
		NewWordCount:     applied.WordCount,
		NewReadingTime:   applied.ReadingTimeSeconds,
		NewTOC:           applied.TOC,
		NewParagraphs:    applied.Paragraphs,
		NewEmbeddedRefs:  applied.EmbeddedRefs,
		NewImageKeys:     applied.ImageKeys,
		Now:              now + 4000,
	})
	if err != nil {
		t.Fatalf("AcceptErrata: %v", err)
	}
	if acceptedErrata.Status != api.ErrataStatusAccepted || updatedArt.CurrentRevision != 2 || rev2 == nil || rev2.ErrataID != errata.ErrataID {
		t.Fatalf("unexpected AcceptErrata outcome: errata=%+v rev=%+v artRev=%d", acceptedErrata, rev2, updatedArt.CurrentRevision)
	}
	if _, _, _, err := st.AcceptErrata(ctx, api.AcceptErrataInput{
		ArticleID:      art.ArticleID,
		ErrataID:       errata.ErrataID,
		ActorAccountID: "author-1",
		Now:            now + 5000,
	}); !errors.Is(err, api.ErrErrataAlreadyReviewed) {
		t.Fatalf("expected ErrErrataAlreadyReviewed, got %v", err)
	}

	// 4. Anthology CRUD, ownership guard, ordering, and atomic subscriptions.
	anth, err := st.CreateAnthology(ctx, api.CreateAnthologyInput{
		OwnerAccountID: "author-1",
		OwnerUID:       101,
		Title:          "Go Microkernel Series",
		Description:    "Deep essays",
		Cover:          "anth-cover-1",
		Now:            now + 6000,
	})
	if err != nil {
		t.Fatalf("CreateAnthology: %v", err)
	}
	// Rejects non-owned article.
	if _, err := st.SetAnthologyArticles(ctx, anth.AnthologyID, "author-1", []api.AnthologyItem{
		{ArticleID: "non-existent-article", Order: 1, ChapterTitle: "Bad"},
	}, now+6500); !errors.Is(err, api.ErrAnthologyArticleAccess) {
		t.Fatalf("expected ErrAnthologyArticleAccess, got %v", err)
	}
	// Accepts owned article.
	anth, err = st.SetAnthologyArticles(ctx, anth.AnthologyID, "author-1", []api.AnthologyItem{
		{ArticleID: art.ArticleID, Order: 1, ChapterTitle: "Part 1"},
	}, now+7000)
	if err != nil || len(anth.Items) != 1 || anth.Items[0].ChapterTitle != "Part 1" {
		t.Fatalf("SetAnthologyArticles: %+v err=%v", anth, err)
	}
	// Verify raw persisted document stores exact camelCase keys for both articles and anthology items.
	var rawAnth datastore.Document
	if err := ds.Collection(anthologiesCollection).FindOne(ctx, datastore.Eq("anthologyId", anth.AnthologyID), datastore.FindOneOptions{}, &rawAnth); err != nil {
		t.Fatalf("raw anthology lookup: %v", err)
	}
	rawItems, ok := rawAnth["items"].([]any)
	if !ok || len(rawItems) != 1 {
		t.Fatalf("expected 1 raw anthology item, got %#v", rawAnth["items"])
	}
	itemMap, ok := rawItems[0].(map[string]any)
	if !ok {
		t.Fatalf("expected map anthology item, got %T", rawItems[0])
	}
	if itemMap["articleId"] != art.ArticleID || itemMap["chapterTitle"] != "Part 1" {
		t.Fatalf("expected camelCase anthology item keys, got %#v", itemMap)
	}
	var rawArt datastore.Document
	if err := ds.Collection(articlesCollection).FindOne(ctx, datastore.Eq("articleId", art.ArticleID), datastore.FindOneOptions{}, &rawArt); err != nil {
		t.Fatalf("raw article lookup: %v", err)
	}
	if _, hasPascal := rawArt["ArticleID"]; hasPascal {
		t.Fatalf("unexpected PascalCase ArticleID: %#v", rawArt)
	}
	if rawArt["authorAccountId"] != "author-1" || rawArt["sanitizedHtml"] == "" {
		t.Fatalf("expected camelCase fields in article doc, got %#v", rawArt)
	}

	// Idempotent subscribe & atomic $inc subscriberCount.
	sub1, created1, err := st.SubscribeAnthology(ctx, anth.AnthologyID, "reader-2", now+8000)
	if err != nil || !created1 || sub1.SubscriberCount != 1 {
		t.Fatalf("SubscribeAnthology #1: count=%d created=%v err=%v", sub1.SubscriberCount, created1, err)
	}
	subDup, createdDup, err := st.SubscribeAnthology(ctx, anth.AnthologyID, "reader-2", now+8100)
	if err != nil || createdDup || subDup.SubscriberCount != 1 {
		t.Fatalf("SubscribeAnthology dup: count=%d created=%v err=%v", subDup.SubscriberCount, createdDup, err)
	}
	sub2, created2, err := st.SubscribeAnthology(ctx, anth.AnthologyID, "reader-3", now+8200)
	if err != nil || !created2 || sub2.SubscriberCount != 2 {
		t.Fatalf("SubscribeAnthology #2: count=%d created=%v err=%v", sub2.SubscriberCount, created2, err)
	}
	subsList, totalSubs, err := st.ListSubscribedAnthologies(ctx, "reader-2", 1, 10)
	if err != nil || totalSubs != 1 || len(subsList) != 1 || subsList[0].AnthologyID != anth.AnthologyID {
		t.Fatalf("ListSubscribedAnthologies: total=%d rows=%+v err=%v", totalSubs, subsList, err)
	}
	unsub1, removed1, err := st.UnsubscribeAnthology(ctx, anth.AnthologyID, "reader-2")
	if err != nil || !removed1 || unsub1.SubscriberCount != 1 {
		t.Fatalf("UnsubscribeAnthology: count=%d removed=%v err=%v", unsub1.SubscriberCount, removed1, err)
	}
	unsubDup, removedDup, err := st.UnsubscribeAnthology(ctx, anth.AnthologyID, "reader-2")
	if err != nil || removedDup || unsubDup.SubscriberCount != 1 {
		t.Fatalf("UnsubscribeAnthology dup: count=%d removed=%v err=%v", unsubDup.SubscriberCount, removedDup, err)
	}

	// 5. AssetReader scans article covers, inline images, and anthology covers.
	var uses []media.Use
	if err := (AssetReader{Store: ds}).AssetUses(ctx, 16, func(p media.Page) error {
		uses = append(uses, p.Uses...)
		return nil
	}); err != nil {
		t.Fatalf("AssetUses: %v", err)
	}
	if len(uses) != 3 {
		t.Fatalf("expected 3 asset uses (article cover, inline img, anthology cover), got %+v", uses)
	}

	// 6. Export & Cleanup (draft/private deleted, public published preserved, subscriptions removed + count decremented).
	draftParsed, err := proc.Process(richtext.Input{Format: api.FormatMarkdown, Markdown: "Private draft content."})
	if err != nil {
		t.Fatal(err)
	}
	draftArt, err := st.CreateArticle(ctx, api.CreateArticleInput{
		AuthorAccountID:    "author-1",
		AuthorUID:          101,
		Title:              "Private Draft",
		Format:             draftParsed.Format,
		Markdown:           draftParsed.Markdown,
		SanitizedHTML:      draftParsed.SanitizedHTML,
		WordCount:          draftParsed.WordCount,
		ReadingTimeSeconds: draftParsed.ReadingTimeSeconds,
		TOC:                draftParsed.TOC,
		Paragraphs:         draftParsed.Paragraphs,
		EmbeddedRefs:       draftParsed.EmbeddedRefs,
		Visibility:         api.VisibilityPrivate,
		Status:             api.StatusDraft,
		AgeRating:          "all",
		CommentPolicy:      api.CommentPolicy{Mode: api.CommentPolicyOpen},
		Now:                now + 9000,
	})
	if err != nil {
		t.Fatal(err)
	}

	bundle, err := st.ExportAccountData(ctx, "author-1")
	if err != nil || len(bundle.Articles) != 2 || len(bundle.Anthologies) != 1 {
		t.Fatalf("ExportAccountData: %+v err=%v", bundle, err)
	}

	if err := st.CleanupAccountData(ctx, "author-1"); err != nil {
		t.Fatalf("CleanupAccountData author-1: %v", err)
	}
	if _, err := st.GetArticle(ctx, draftArt.ArticleID); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("expected private draft deleted on cleanup, got %v", err)
	}
	if _, err := st.GetArticle(ctx, art.ArticleID); err != nil {
		t.Fatalf("expected public published article preserved after cleanup, got %v", err)
	}
	if err := st.CleanupAccountData(ctx, "reader-3"); err != nil {
		t.Fatalf("CleanupAccountData reader-3: %v", err)
	}
	afterReaderCleanup, err := st.GetAnthology(ctx, anth.AnthologyID)
	if err != nil || afterReaderCleanup.SubscriberCount != 0 {
		t.Fatalf("expected anthology subscriberCount=0 after reader-3 cleanup, got %+v err=%v", afterReaderCleanup, err)
	}

	// 7. Delete article archives into removed-articles.
	if err := st.DeleteArticle(ctx, art.ArticleID, "author-1", false, now+10000); err != nil {
		t.Fatalf("DeleteArticle: %v", err)
	}
	removedCount, err := ds.Collection(removedArticlesCollection).Count(ctx, datastore.Eq("articleId", art.ArticleID))
	if err != nil || removedCount != 1 {
		t.Fatalf("expected archived row in removed-articles, count=%d err=%v", removedCount, err)
	}
}

func TestArticleStoreTagQueriesAndExcludedFilters(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.articles", Schema())

	stats, err := ds.Inspect(ctx, articlesCollection)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	var foundTagIdx bool
	for _, idx := range stats.Indexes {
		if idx.Name == "articles_status_tagIds_publishedAt_desc" {
			foundTagIdx = true
		}
	}
	if !foundTagIdx {
		t.Fatal("expected index articles_status_tagIds_publishedAt_desc")
	}

	st := &ArticleStore{Store: ds}
	proc := richtext.New()
	parsed, err := proc.Process(richtext.Input{Format: api.FormatMarkdown, Markdown: "Structured tag test body."})
	if err != nil {
		t.Fatal(err)
	}
	baseNow := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC).UnixMilli()

	a1, err := st.CreateArticle(ctx, api.CreateArticleInput{
		AuthorAccountID: "author-a",
		AuthorUID:       1,
		Title:           "Tagged One",
		Format:          parsed.Format,
		Markdown:        parsed.Markdown,
		SanitizedHTML:   parsed.SanitizedHTML,
		WordCount:       parsed.WordCount,
		TagIDs:          []int64{10, 20},
		Visibility:      api.VisibilityPublic,
		Status:          api.StatusPublished,
		AgeRating:       "all",
		CommentPolicy:   api.CommentPolicy{Mode: api.CommentPolicyOpen},
		Now:             baseNow,
	})
	if err != nil {
		t.Fatal(err)
	}
	a2, err := st.CreateArticle(ctx, api.CreateArticleInput{
		AuthorAccountID: "author-b",
		AuthorUID:       2,
		Title:           "Tagged Two",
		Format:          parsed.Format,
		Markdown:        parsed.Markdown,
		SanitizedHTML:   parsed.SanitizedHTML,
		WordCount:       parsed.WordCount,
		TagIDs:          []int64{20, 30},
		Visibility:      api.VisibilityPublic,
		Status:          api.StatusPublished,
		AgeRating:       "all",
		CommentPolicy:   api.CommentPolicy{Mode: api.CommentPolicyOpen},
		Now:             baseNow + 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Sponsors-only article must NOT appear in public tag queries.
	_, err = st.CreateArticle(ctx, api.CreateArticleInput{
		AuthorAccountID: "author-a",
		AuthorUID:       1,
		Title:           "Sponsor Only Tagged",
		Format:          parsed.Format,
		Markdown:        parsed.Markdown,
		SanitizedHTML:   parsed.SanitizedHTML,
		WordCount:       parsed.WordCount,
		TagIDs:          []int64{10, 20},
		Visibility:      api.VisibilitySponsorsOnly,
		Status:          api.StatusPublished,
		AgeRating:       "all",
		CommentPolicy:   api.CommentPolicy{Mode: api.CommentPolicyOpen},
		Now:             baseNow + 2000,
	})
	if err != nil {
		t.Fatal(err)
	}

	byTag, hasMore, err := st.ListArticlesByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{20}, Limit: 10})
	if err != nil || hasMore || len(byTag) != 2 || byTag[0].ArticleID != a2.ArticleID || byTag[1].ArticleID != a1.ArticleID {
		t.Fatalf("ListArticlesByTagIDs: rows=%+v hasMore=%v err=%v", byTag, hasMore, err)
	}
	cnt, err := st.CountArticlesByTagIDs(ctx, []int64{20})
	if err != nil || cnt != 2 {
		t.Fatalf("CountArticlesByTagIDs: %d err=%v", cnt, err)
	}

	filtered, total, err := st.ListPublicArticles(ctx, api.ListArticlesQuery{
		ExcludedAuthors: []string{"author-b"},
		ExcludedTagIDs:  []int64{30},
		Page:            1,
		PageSize:        10,
	})
	if err != nil || total != 1 || len(filtered) != 1 || filtered[0].ArticleID != a1.ArticleID {
		t.Fatalf("ListPublicArticles excluded filters: total=%d rows=%+v err=%v", total, filtered, err)
	}
}

func TestWorkingDraftIsolationCollaboratorsCircleSovereigntyAttachmentsAndIndexes(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.articles", Schema())

	// 1. Verify maintenance.inspect@1 confirms zero missing indexes across all 9 collections.
	findings, err := Inspection(ds).Inspect(ctx)
	if err != nil {
		t.Fatalf("Inspection: %v", err)
	}
	for _, f := range findings {
		if f.Class == "index.missing" {
			t.Fatalf("missing declared index in schema: %+v", f)
		}
	}

	st := &ArticleStore{Store: ds}
	proc := richtext.New()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC).UnixMilli()

	// 2. Empty working draft creation -> CAS auto-save -> publish mints articleNo + DA1... + Revision #1.
	shell, draft1, err := st.CreateWorkingDraft(ctx, api.CreateWorkingDraftInput{
		AuthorAccountID: "author-u1",
		AuthorUID:       1001,
		Now:             now,
	})
	if err != nil || shell.ArticleNo != 0 || shell.CurrentRevision != 0 || draft1.DraftVersion != 1 {
		t.Fatalf("CreateWorkingDraft: shell=%+v draft=%+v err=%v", shell, draft1, err)
	}

	titleV1 := "Unified Community Kernel"
	mdV1 := "# Intro\n\nLive published v1 body."
	draft2, _, err := st.SaveWorkingDraft(ctx, api.SaveWorkingDraftInput{
		ArticleID:            shell.ArticleID,
		ActorAccountID:       "author-u1",
		ExpectedDraftVersion: 1,
		Title:                &titleV1,
		Markdown:             &mdV1,
		Now:                  now + 100,
	})
	if err != nil || draft2.DraftVersion != 2 {
		t.Fatalf("SaveWorkingDraft #1: %+v err=%v", draft2, err)
	}
	// Stale CAS version must fail with 409 sentinel + latest server draft.
	if _, conflict, err := st.SaveWorkingDraft(ctx, api.SaveWorkingDraftInput{
		ArticleID:            shell.ArticleID,
		ActorAccountID:       "author-u1",
		ExpectedDraftVersion: 1,
		Title:                &titleV1,
		Now:                  now + 150,
	}); !errors.Is(err, api.ErrDraftVersionConflict) || conflict.DraftVersion != 2 {
		t.Fatalf("expected ErrDraftVersionConflict at version 2, got conflict=%+v err=%v", conflict, err)
	}

	compiledV1, err := proc.Process(richtext.Input{Format: api.FormatMarkdown, Markdown: mdV1})
	if err != nil {
		t.Fatal(err)
	}
	pubStatus := api.StatusPublished
	published, err := st.UpdateArticle(ctx, api.UpdateArticleInput{
		ArticleID:          shell.ArticleID,
		ActorAccountID:     "author-u1",
		Title:              &titleV1,
		Format:             &compiledV1.Format,
		Markdown:           &compiledV1.Markdown,
		ASTBlocks:          compiledV1.ASTBlocks,
		ASTBlocksSet:       true,
		SanitizedHTML:      &compiledV1.SanitizedHTML,
		WordCount:          &compiledV1.WordCount,
		ReadingTimeSeconds: &compiledV1.ReadingTimeSeconds,
		TOC:                compiledV1.TOC,
		Paragraphs:         compiledV1.Paragraphs,
		ContentUpdated:     true,
		Status:             &pubStatus,
		ClearWorkingDraft:  true,
		Now:                now + 200,
	})
	if err != nil || published.ArticleNo <= 0 || len(published.ShortCode) != 12 || published.CurrentRevision != 1 || published.HasUnpublishedDraft {
		t.Fatalf("publish working draft: %+v err=%v", published, err)
	}

	// Verify dual-track lookup by cv<articleNo> and DA1... shortcode.
	res, ok, err := st.Resolve(ctx, published.ShortCode)
	if err != nil || !ok || res.ArticleID != published.ArticleID {
		t.Fatalf("Resolve(%s) failed: %+v ok=%v err=%v", published.ShortCode, res, ok, err)
	}
	byCV, err := st.GetArticle(ctx, "cv"+strconv.FormatInt(published.ArticleNo, 10))
	if err != nil || byCV.ArticleID != published.ArticleID {
		t.Fatalf("GetArticle by cv<articleNo> failed: %+v err=%v", byCV, err)
	}
	byDA, err := st.GetArticle(ctx, published.ShortCode)
	if err != nil || byDA.ArticleID != published.ArticleID {
		t.Fatalf("GetArticle by DA1 shortcode failed: %+v err=%v", byDA, err)
	}

	// 3. Auto-saving an in-progress v2 working draft on a PUBLISHED v1 article MUST NOT overwrite live v1 or bump CurrentRevision!
	titleV2 := "Work in progress v2"
	mdV2 := "# Intro\n\nUnpublished v2 rewrite."
	savedV2Draft, _, err := st.SaveWorkingDraft(ctx, api.SaveWorkingDraftInput{
		ArticleID:            published.ArticleID,
		ActorAccountID:       "author-u1",
		ExpectedDraftVersion: 1,
		Title:                &titleV2,
		Markdown:             &mdV2,
		Now:                  now + 300,
	})
	if err != nil || savedV2Draft.BaseRevision != 1 {
		t.Fatalf("SaveWorkingDraft on live article: %+v err=%v", savedV2Draft, err)
	}
	liveCheck, err := st.GetArticle(ctx, published.ShortCode)
	if err != nil || liveCheck.Title != titleV1 || liveCheck.Markdown != mdV1 || liveCheck.CurrentRevision != 1 || !liveCheck.HasUnpublishedDraft {
		t.Fatalf("live v1 article was mutated by working draft save! got %+v", liveCheck)
	}

	// 4. Collaborator handshake mounts accepted co-authored article onto co-author's Space & Feed.
	if _, err := st.InviteCollaborator(ctx, api.InviteCollaboratorInput{
		ArticleID:      published.ArticleID,
		ActorAccountID: "author-u1",
		TargetAccount:  "coauthor-u2",
		TargetUID:      2002,
		RoleLabel:      " Reviewer ",
		SortOrder:      1,
		Now:            now + 400,
	}); err != nil {
		t.Fatalf("InviteCollaborator: %v", err)
	}
	_, withCollab, err := st.RespondCollaboration(ctx, published.ArticleID, "coauthor-u2", true, now+500)
	if err != nil || len(withCollab.CollaboratorUIDs) != 1 || withCollab.CollaboratorUIDs[0] != 2002 {
		t.Fatalf("RespondCollaboration: %+v err=%v", withCollab, err)
	}
	coSpace, _, err := st.ListSpaceArticles(ctx, api.SpaceListQuery{AuthorAccountID: "coauthor-u2", Limit: 10})
	if err != nil || len(coSpace) != 1 || coSpace[0].ArticleID != published.ArticleID {
		t.Fatalf("expected co-authored article in coauthor space, got %+v err=%v", coSpace, err)
	}

	// 5. Private circle mounting clamps visibility to circle_members_only, and moderator ejection
	// non-destructively detaches circleId and reverts visibility to private WITHOUT deleting the article!
	mounted, err := st.MountToCircle(ctx, api.CircleMountInput{
		ArticleID:      published.ArticleID,
		ActorAccountID: "author-u1",
		CircleID:       "priv-circle-1",
		PrivateCircle:  true,
		Now:            now + 600,
	})
	if err != nil || mounted.Visibility != api.VisibilityCircleMembersOnly {
		t.Fatalf("expected circle_members_only on private circle mount, got %+v err=%v", mounted, err)
	}
	ejected, detachedID, err := st.UnmountFromCircle(ctx, api.CircleUnmountInput{
		ArticleID:       published.ArticleID,
		ActorAccountID:  "circle-mod-u9",
		ActorUID:        9009,
		IsModerator:     true,
		WasPrivateVenue: true,
		Reason:          "Off-topic for private lab",
		Now:             now + 700,
	})
	if err != nil || detachedID != "priv-circle-1" || ejected.CircleID != "" || ejected.Visibility != api.VisibilityPrivate {
		t.Fatalf("expected private clamp & preserved article on private-circle eject, got %+v err=%v", ejected, err)
	}

	// 6. Comment commit hook separates main-floor bump, Sage non-bump, and margin annotation counts.
	beforeReply := ejected.LastRepliedAt
	if err := st.ApplyCommentCommit(ctx, content.CommentCommitEvent{
		TargetID:    published.ArticleID,
		Sage:        true,
		Delta:       1,
		CommittedAt: beforeReply + 5000,
	}, 1.5); err != nil {
		t.Fatal(err)
	}
	afterSage, _ := st.GetArticle(ctx, published.ArticleID)
	if afterSage.ReplyCount != 1 || afterSage.LastRepliedAt != beforeReply {
		t.Fatalf("Sage comment should increment replyCount without bumping lastRepliedAt: %+v (want lastRepliedAt=%d)", afterSage, beforeReply)
	}
	if err := st.ApplyCommentCommit(ctx, content.CommentCommitEvent{
		TargetID:    published.ArticleID,
		BlockID:     published.ASTBlocks[1].ID,
		Delta:       1,
		CommittedAt: beforeReply + 9000,
	}, 1.5); err != nil {
		t.Fatal(err)
	}
	afterAnnot, _ := st.GetArticle(ctx, published.ArticleID)
	if afterAnnot.AnnotationCount != 1 || afterAnnot.ReplyCount != 1 || afterAnnot.LastRepliedAt != beforeReply {
		t.Fatalf("Margin annotation should increment annotationCount only: %+v", afterAnnot)
	}
	if err := st.ApplyCommentCommit(ctx, content.CommentCommitEvent{
		TargetID:    published.ArticleID,
		Sage:        false,
		Delta:       1,
		CommittedAt: beforeReply + 12000,
	}, 1.5); err != nil {
		t.Fatal(err)
	}
	afterBump, _ := st.GetArticle(ctx, published.ArticleID)
	if afterBump.ReplyCount != 2 || afterBump.LastRepliedAt != beforeReply+12000 {
		t.Fatalf("Normal main-floor comment should bump lastRepliedAt: %+v", afterBump)
	}

	// 7. Controlled attachment binding & download counter.
	att, err := st.BindAttachment(ctx, api.BindAttachmentInput{
		ArticleID:         published.ArticleID,
		UploaderAccountID: "author-u1",
		AssetKey:          "article-attachment-u1-dataset.pdf",
		Filename:          "dataset.pdf",
		MIMEType:          "application/pdf",
		SizeBytes:         24576,
		SHA256:            "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		MaxPerArticle:     16,
		Now:               now + 800,
	})
	if err != nil || att.AttachmentID == "" {
		t.Fatalf("BindAttachment: %+v err=%v", att, err)
	}
	dlAtt, err := st.IncrementAttachmentDownload(ctx, published.ArticleID, att.AttachmentID)
	if err != nil || dlAtt.DownloadCount != 1 {
		t.Fatalf("IncrementAttachmentDownload: %+v err=%v", dlAtt, err)
	}
}
