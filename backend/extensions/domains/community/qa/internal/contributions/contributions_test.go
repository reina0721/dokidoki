package contributions

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type stubBlocking struct {
	blockedPairs map[string]bool
}

func (b stubBlocking) BlockRelations(_ context.Context, viewer, author string, _ int64) (bool, bool, bool, error) {
	return b.blockedPairs[viewer+"->"+author], b.blockedPairs[author+"->"+viewer], false, nil
}

func TestQAContributionsEndToEnd(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.qa", store.Schema())
	st := &store.QAStore{Store: ds}
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC).UnixMilli()

	q, err := st.CreateQuestion(ctx, api.CreateQuestionInput{
		AuthorAccountID: "u-author",
		AuthorUID:       1001,
		Title:           "Go interface design for microkernels",
		BodyMarkdown:    "How to keep leaf boundaries clean?",
		BodyHTML:        "<p>How to keep leaf boundaries clean?</p>",
		Topics:          []string{"Go"},
		TagIDs:          []int64{42, 99},
		ImageKeys:       []string{"qa-image-1.webp"},
		Now:             now,
	})
	if err != nil {
		t.Fatal(err)
	}
	a, err := st.CreateAnswer(ctx, api.CreateAnswerInput{
		QuestionID:      q.QuestionID,
		AuthorAccountID: "u-solver",
		AuthorUID:       2002,
		BodyMarkdown:    "Use unnamed struct aliases for narrow ports.",
		BodyHTML:        "<p>Use unnamed struct aliases for narrow ports.</p>",
		Now:             now + 1000,
	})
	if err != nil {
		t.Fatal(err)
	}

	blocking := stubBlocking{blockedPairs: map[string]bool{"u-blocked->u-author": true}}

	// 1. comments.targets@1 for "question" and "answer".
	qTarget := NewQuestionCommentTargetResolver(st, blocking)
	resOK, found, err := qTarget.Resolve(ctx, q.QuestionID, "u-reader", "")
	if err != nil || !found || !resOK.Accessible || resOK.Policy.Mode != "open" {
		t.Fatalf("question comment target resolve: %+v found=%v err=%v", resOK, found, err)
	}
	resBlocked, found, err := qTarget.Resolve(ctx, q.QuestionID, "u-blocked", "")
	if err != nil || !found || resBlocked.Accessible || resBlocked.DenyingReason != "blocked" {
		t.Fatalf("expected blocked viewer denied on question comment target: %+v err=%v", resBlocked, err)
	}

	aTarget := NewAnswerCommentTargetResolver(st, blocking)
	aRes, found, err := aTarget.Resolve(ctx, a.AnswerID, "u-reader", "")
	if err != nil || !found || !aRes.Accessible || aRes.TargetType != "answer" {
		t.Fatalf("answer comment target resolve: %+v found=%v err=%v", aRes, found, err)
	}

	// 2. space.works@1.
	sp := NewSpaceProvider(st)
	works, _, err := sp.ListWorks(ctx, content.SpaceQuery{AuthorAccountID: "u-author", Limit: 10})
	if err != nil || len(works) != 1 || works[0].ID != q.QuestionID {
		t.Fatalf("space.ListWorks: %+v err=%v", works, err)
	}
	cnt, err := sp.CountWorks(ctx, content.SpaceQuery{AuthorAccountID: "u-author"})
	if err != nil || cnt != 1 {
		t.Fatalf("space.CountWorks: %d err=%v", cnt, err)
	}

	// 3. content.embed-resolvers@1 for question and answer.
	qEmb := NewQuestionEmbedResolver(st)
	qCards, err := qEmb.BatchResolve(ctx, "u-reader", []string{q.QuestionID, "missing-id"})
	if err != nil || !qCards[q.QuestionID].Available || qCards["missing-id"].Available {
		t.Fatalf("question embed resolve: %+v err=%v", qCards, err)
	}
	aEmb := NewAnswerEmbedResolver(st)
	aCards, err := aEmb.BatchResolve(ctx, "u-reader", []string{a.AnswerID})
	if err != nil || !aCards[a.AnswerID].Available || aCards[a.AnswerID].Title != q.Title {
		t.Fatalf("answer embed resolve: %+v err=%v", aCards, err)
	}

	// 4. feed.sources@1.
	fd := NewFeedSource(st)
	feedItems, _, err := fd.ListFeed(ctx, content.FeedQuery{AuthorAccountIDs: []string{"u-author"}, Limit: 10})
	if err != nil || len(feedItems) != 1 || feedItems[0].ID != q.QuestionID {
		t.Fatalf("feed.ListFeed: %+v err=%v", feedItems, err)
	}

	// 5. search.sources@1 (kind "qa").
	sr := NewSearchSource(st)
	searchItems, err := sr.SearchLocal(ctx, content.SearchFallbackQuery{Keyword: "microkernels", Limit: 10})
	if err != nil || len(searchItems) != 1 || searchItems[0].Kind != "qa" {
		t.Fatalf("search.SearchLocal: %+v err=%v", searchItems, err)
	}

	// 6. tags.content-sources@1.
	tc := NewTagContentSource(st)
	tagItems, _, err := tc.ListByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{42}, Limit: 10})
	if err != nil || len(tagItems) != 1 || tagItems[0].ID != q.QuestionID {
		t.Fatalf("tags.ListByTagIDs: %+v err=%v", tagItems, err)
	}
	tagCount, err := tc.CountByTags(ctx, []int64{42})
	if err != nil || tagCount != 1 {
		t.Fatalf("tags.CountByTags: %d err=%v", tagCount, err)
	}

	// 7. moderation.targets@1 snapshot, remove, restore.
	modQ := NewQuestionModerationTarget(st, nil, nil)
	snap, ok, err := modQ.Snapshot(ctx, q.QuestionID)
	if err != nil || !ok || snap.Title != q.Title {
		t.Fatalf("modQ.Snapshot: %+v ok=%v err=%v", snap, ok, err)
	}
	if err := modQ.Remove(ctx, q.QuestionID, "mod-1", "violation"); err != nil {
		t.Fatalf("modQ.Remove: %v", err)
	}
	qRemoved, err := st.GetQuestion(ctx, q.QuestionID)
	if err != nil || qRemoved.Status != api.QuestionStatusDeleted {
		t.Fatalf("expected deleted status after moderation remove: %+v err=%v", qRemoved, err)
	}
	if err := modQ.Restore(ctx, q.QuestionID, "mod-1", "appeal approved"); err != nil {
		t.Fatalf("modQ.Restore: %v", err)
	}
	qRestored, err := st.GetQuestion(ctx, q.QuestionID)
	if err != nil || qRestored.Status != api.QuestionStatusOpen {
		t.Fatalf("expected open status restored: %+v err=%v", qRestored, err)
	}

	modA := NewAnswerModerationTarget(st, nil)
	if err := modA.Remove(ctx, a.AnswerID, "mod-1", "spam"); err != nil {
		t.Fatalf("modA.Remove: %v", err)
	}
	if err := modA.Restore(ctx, a.AnswerID, "mod-1", "restored"); err != nil {
		t.Fatalf("modA.Restore: %v", err)
	}

	// 8. dataexport.sources@1 and accounts.cleanup@1.
	exp := NewExportSource(st)
	rawExport, err := exp.Export(ctx, "u-author")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(rawExport, &parsed); err != nil {
		t.Fatalf("export JSON invalid: %v", err)
	}
	if qs, _ := parsed["questions"].([]any); len(qs) != 1 {
		t.Fatalf("expected 1 exported question, got %+v", parsed["questions"])
	}

	cl := NewCleanupHook(st)
	if err := cl.AnonymizeAccount(ctx, "u-solver"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
}
