package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type spyAssetRefs struct {
	mu          sync.Mutex
	attached    []string
	detached    []string
	rejectOwner string
}

func (s *spyAssetRefs) Attach(_ context.Context, owner, purpose, entity, slot, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rejectOwner != "" && owner == s.rejectOwner {
		return errors.New("asset ownership mismatch")
	}
	s.attached = append(s.attached, owner+"|"+purpose+"|"+entity+"|"+slot+"|"+name)
	return nil
}

func (s *spyAssetRefs) Mark(_ context.Context, _, _ string) error { return nil }

func (s *spyAssetRefs) Detach(_ context.Context, owner, purpose, entity, slot string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detached = append(s.detached, owner+"|"+purpose+"|"+entity+"|"+slot)
	return nil
}

func TestQAStoreOneAnswerPerUserRevisionsVotingCollapseAndAssets(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.qa", Schema())

	refs := &spyAssetRefs{}
	st := &QAStore{
		Store:      ds,
		References: refs,
	}
	now := time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC).UnixMilli()

	// 1. Create question with held bounty & qa-image asset.
	q, err := st.CreateQuestion(ctx, api.CreateQuestionInput{
		AuthorAccountID: "author-1",
		AuthorUID:       1001,
		Title:           "How to tune MongoDB 8.0 transactions?",
		BodyMarkdown:    "Question body",
		BodyHTML:        "<p>Question body</p>",
		Topics:          []string{"MongoDB"},
		TagIDs:          []int64{10, 20},
		ImageKeys:       []string{"qa-image-author-1-a.webp"},
		BountyCoins:     50,
		BountyEscrowID:  "qa-bounty-q1",
		BountyStatus:    api.BountyStatusHeld,
		BountyExpiresAt: now + 3600_000,
		Now:             now,
	})
	if err != nil {
		t.Fatalf("CreateQuestion: %v", err)
	}

	// Disallow delete while bounty is held.
	if err := st.DeleteQuestion(ctx, q.QuestionID, now+1000); !errors.Is(err, api.ErrQuestionHasHeldBounty) {
		t.Fatalf("expected ErrQuestionHasHeldBounty on delete, got %v", err)
	}

	// 2. Append supplement.
	qAfterSupp, supp, err := st.AppendSupplement(ctx, api.AppendSupplementInput{
		QuestionID:   q.QuestionID,
		BodyMarkdown: "Added repro steps",
		BodyHTML:     "<p>Added repro steps</p>",
		Now:          now + 2000,
	})
	if err != nil || len(qAfterSupp.Supplements) != 1 || supp.SupplementID == "" {
		t.Fatalf("AppendSupplement: q=%+v supp=%+v err=%v", qAfterSupp, supp, err)
	}

	// 3. Enforce 1-answer-per-user partial unique index.
	a1, err := st.CreateAnswer(ctx, api.CreateAnswerInput{
		QuestionID:      q.QuestionID,
		AuthorAccountID: "ans-user-1",
		AuthorUID:       2001,
		BodyMarkdown:    "Initial answer v1",
		BodyHTML:        "<p>Initial answer v1</p>",
		ImageKeys:       []string{"qa-image-ans-1.webp"},
		ChangeSummary:   "v1",
		Now:             now + 3000,
	})
	if err != nil || a1.CurrentRevision != 1 {
		t.Fatalf("CreateAnswer #1: ans=%+v err=%v", a1, err)
	}
	if _, err := st.CreateAnswer(ctx, api.CreateAnswerInput{
		QuestionID:      q.QuestionID,
		AuthorAccountID: "ans-user-1",
		AuthorUID:       2001,
		BodyMarkdown:    "Duplicate answer should fail",
		BodyHTML:        "<p>Duplicate</p>",
		Now:             now + 4000,
	}); !errors.Is(err, api.ErrAnswerAlreadyExists) {
		t.Fatalf("expected ErrAnswerAlreadyExists from partial unique index, got %v", err)
	}

	// 4. Edit answer -> creates immutable revision #2.
	a1v2, rev2, err := st.UpdateAnswer(ctx, api.UpdateAnswerInput{
		AnswerID:        a1.AnswerID,
		EditorAccountID: "ans-user-1",
		EditorUID:       2001,
		BodyMarkdown:    "Amended answer v2",
		BodyHTML:        "<p>Amended answer v2</p>",
		ChangeSummary:   "clarified retry backoff",
		Now:             now + 5000,
	})
	if err != nil || a1v2.CurrentRevision != 2 || rev2.RevisionNumber != 2 {
		t.Fatalf("UpdateAnswer: ans=%+v rev=%+v err=%v", a1v2, rev2, err)
	}
	revs, revTotal, err := st.ListAnswerRevisions(ctx, a1.AnswerID, 1, 10)
	if err != nil || revTotal != 2 || len(revs) != 2 || revs[0].RevisionNumber != 2 || revs[1].RevisionNumber != 1 {
		t.Fatalf("ListAnswerRevisions: total=%d revs=%+v err=%v", revTotal, revs, err)
	}

	// 5. Voting, auto-collapse trigger, recovery, and moderator manual collapse preservation.
	for i := 0; i < 5; i++ {
		voter := "downvoter-" + string(rune('a'+i))
		out, err := st.VoteAnswer(ctx, api.VoteAnswerInput{
			AnswerID:                a1.AnswerID,
			AccountID:               voter,
			Value:                   -1,
			LowQualityMinDownvotes:  5,
			LowQualityDownvoteRatio: 0.65,
			Now:                     now + 6000 + int64(i),
		})
		if err != nil {
			t.Fatalf("downvote %d: %v", i, err)
		}
		if i < 4 && out.Answer.Collapsed {
			t.Fatalf("unexpected early auto-collapse at %d downvotes", i+1)
		}
		if i == 4 && (!out.Answer.Collapsed || out.Answer.CollapseReason != api.CollapseReasonLowQualityRatio) {
			t.Fatalf("expected auto-collapse at 5/5 downvotes, got %+v", out.Answer)
		}
	}

	// Default list hides collapsed answer; includeCollapsed=true exposes it.
	visible, totalVis, err := st.ListAnswers(ctx, api.ListAnswersQuery{QuestionID: q.QuestionID, Sort: api.AnswerSortWeighted, IncludeCollapsed: false})
	if err != nil || totalVis != 0 || len(visible) != 0 {
		t.Fatalf("expected collapsed answer hidden by default, got total=%d err=%v", totalVis, err)
	}
	allAns, totalAll, err := st.ListAnswers(ctx, api.ListAnswersQuery{QuestionID: q.QuestionID, Sort: api.AnswerSortWeighted, IncludeCollapsed: true})
	if err != nil || totalAll != 1 || len(allAns) != 1 {
		t.Fatalf("expected collapsed answer returned with includeCollapsed=true, got total=%d err=%v", totalAll, err)
	}

	// 3 upvotes bring ratio to 5/8 = 0.625 < 0.65 -> clears auto-collapse automatically!
	var recovered api.VoteAnswerOutcome
	for i := 0; i < 3; i++ {
		recovered, err = st.VoteAnswer(ctx, api.VoteAnswerInput{
			AnswerID:                a1.AnswerID,
			AccountID:               "upvoter-" + string(rune('a'+i)),
			Value:                   1,
			LowQualityMinDownvotes:  5,
			LowQualityDownvoteRatio: 0.65,
			Now:                     now + 7000 + int64(i),
		})
		if err != nil {
			t.Fatalf("upvote %d: %v", i, err)
		}
	}
	if recovered.Answer.Collapsed || recovered.Answer.CollapseReason != "" {
		t.Fatalf("expected auto-collapse cleared on ratio recovery, got %+v", recovered.Answer)
	}

	// Moderator manual collapse must survive subsequent upvotes!
	modCollapsed, err := st.SetAnswerCollapse(ctx, api.SetAnswerCollapseInput{
		AnswerID:           a1.AnswerID,
		Collapsed:          true,
		Reason:             "spam_links",
		ModeratorAccountID: "mod-1",
		Now:                now + 8000,
	})
	if err != nil || !modCollapsed.Collapsed || !modCollapsed.CollapsedByModerator || modCollapsed.CollapseReason != "spam_links" {
		t.Fatalf("SetAnswerCollapse: %+v err=%v", modCollapsed, err)
	}
	afterMoreUp, err := st.VoteAnswer(ctx, api.VoteAnswerInput{
		AnswerID:                a1.AnswerID,
		AccountID:               "upvoter-extra",
		Value:                   1,
		LowQualityMinDownvotes:  5,
		LowQualityDownvoteRatio: 0.65,
		Now:                     now + 9000,
	})
	if err != nil || !afterMoreUp.Answer.Collapsed || !afterMoreUp.Answer.CollapsedByModerator || afterMoreUp.Answer.CollapseReason != "spam_links" {
		t.Fatalf("moderator manual collapse must survive upvotes: %+v err=%v", afterMoreUp.Answer, err)
	}

	// 6. Soft-deleting non-accepted answer frees the user to post a fresh active answer!
	if err := st.DeleteAnswer(ctx, a1.AnswerID, now+10000); err != nil {
		t.Fatalf("DeleteAnswer: %v", err)
	}
	a1Reborn, err := st.CreateAnswer(ctx, api.CreateAnswerInput{
		QuestionID:      q.QuestionID,
		AuthorAccountID: "ans-user-1",
		AuthorUID:       2001,
		BodyMarkdown:    "Fresh answer after delete",
		BodyHTML:        "<p>Fresh</p>",
		Now:             now + 11000,
	})
	if err != nil || a1Reborn.AnswerID == a1.AnswerID {
		t.Fatalf("expected fresh active answer after soft-deleting prior answer, got %+v err=%v", a1Reborn, err)
	}

	// 7. Accepting answer pins it and prevents deletion.
	acceptedQ, _, err := st.ProjectBounty(ctx, api.BountySettlement{
		QuestionID: q.QuestionID, Status: api.BountyStatusSettledAccepted,
		Payouts: []api.BountyPayoutRecord{{AnswerID: a1Reborn.AnswerID, RecipientAccountID: a1Reborn.AuthorAccountID, Amount: 50, SettledAt: now + 12000}}, Now: now + 12000,
	})
	if err != nil {
		t.Fatal(err)
	}
	acceptedA, err := st.GetAnswer(ctx, a1Reborn.AnswerID)
	if err != nil || acceptedQ.Status != api.QuestionStatusResolved || !acceptedA.Accepted {
		t.Fatalf("AcceptAnswer: q=%+v a=%+v err=%v", acceptedQ, acceptedA, err)
	}
	if err := st.DeleteAnswer(ctx, a1Reborn.AnswerID, now+13000); !errors.Is(err, api.ErrCannotDeleteAccepted) {
		t.Fatalf("expected ErrCannotDeleteAccepted, got %v", err)
	}

	// 8. AssetReader scans both question and answer qa-image keys.
	var uses []media.Use
	reader := AssetReader{Store: ds}
	if err := reader.AssetUses(ctx, 50, func(page media.Page) error {
		uses = append(uses, page.Uses...)
		return nil
	}); err != nil {
		t.Fatalf("AssetUses: %v", err)
	}
	if len(uses) < 2 {
		t.Fatalf("expected at least 2 asset uses scanned (question + answer), got %+v", uses)
	}

	// 9. Blocked authors and blocked tags filtering on ListQuestions.
	filteredByAuthor, totalAuth, err := st.ListQuestions(ctx, api.ListQuestionsQuery{
		BlockedAuthors: []string{"author-1"},
	})
	if err != nil || totalAuth != 0 || len(filteredByAuthor) != 0 {
		t.Fatalf("expected blocked author filtered out, got total=%d err=%v", totalAuth, err)
	}
	filteredByTag, totalTag, err := st.ListQuestions(ctx, api.ListQuestionsQuery{
		TagIDs:        []int64{10},
		BlockedTagIDs: []int64{20},
	})
	if err != nil || totalTag != 0 || len(filteredByTag) != 0 {
		t.Fatalf("expected blocked tag filtered out even when another tag matches, got total=%d err=%v", totalTag, err)
	}

	// 10. Export and cleanup.
	bundle, err := st.ExportAccountData(ctx, "ans-user-1")
	if err != nil || len(bundle.Answers) == 0 || len(bundle.Revisions) == 0 {
		t.Fatalf("ExportAccountData: %+v err=%v", bundle, err)
	}
	if err := st.CleanupAccountData(ctx, "ans-user-1"); err != nil {
		t.Fatalf("CleanupAccountData: %v", err)
	}
}
