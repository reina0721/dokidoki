package store

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func setupDatastore(t *testing.T) (*CocreateStore, func(t *testing.T)) {
	t.Helper()
	ds := datastoretest.NewStore(t, "domains.cocreate", Schema())
	st := &CocreateStore{
		Store: ds,
	}
	verifyIndexes := func(t *testing.T) {
		t.Helper()
		findings, err := maintenance.Inspection(ds).Inspect(t.Context())
		if err != nil {
			t.Fatalf("maintenance.Inspection: %v", err)
		}
		for _, f := range findings {
			if f.Class == "index.missing-definition" {
				t.Errorf("unexpected missing index finding: %+v", f)
			}
		}
	}
	return st, verifyIndexes
}

func TestConcurrentPollDoubleVoteAndMultiUserTallies(t *testing.T) {
	st, verifyIndexes := setupDatastore(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC).UnixMilli()

	// 1. Create anonymous poll + race 20 concurrent double-votes from the SAME user!
	poll, err := st.CreatePoll(ctx, api.CreatePollInput{
		CreatorAccountID:      "creator-1",
		CreatorUID:            1,
		Title:                 "Concurrent Vote Guard",
		SelectionMode:         api.SelectionModeMultiple,
		MinChoices:            1,
		MaxChoices:            2,
		Anonymous:             true,
		HideResultsBeforeVote: true,
		Options: []api.PollOption{
			{OptionID: "opt_a", Text: "Alpha", ImageKey: "uploads/creator-1/poll-image/a.png"},
			{OptionID: "opt_b", Text: "Beta"},
			{OptionID: "opt_c", Text: "Gamma"},
		},
		Now: now,
	})
	if err != nil {
		t.Fatalf("CreatePoll: %v", err)
	}

	const sameUserRacers = 20
	var wins, alreadyVoted, otherErrs atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < sameUserRacers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, vErr := st.CastPollVote(ctx, api.CastVoteInput{
				PollID:    poll.PollID,
				AccountID: "racer-same",
				UID:       100,
				OptionIDs: []string{"opt_a", "opt_b"},
				Now:       now + 1000,
			})
			switch {
			case vErr == nil:
				wins.Add(1)
			case errors.Is(vErr, api.ErrPollAlreadyVoted):
				alreadyVoted.Add(1)
			default:
				otherErrs.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if wins.Load() != 1 || alreadyVoted.Load() != sameUserRacers-1 || otherErrs.Load() != 0 {
		t.Fatalf("same-user race: wins=%d alreadyVoted=%d otherErrs=%d", wins.Load(), alreadyVoted.Load(), otherErrs.Load())
	}

	afterSame, err := st.GetPoll(ctx, poll.PollID)
	if err != nil {
		t.Fatalf("GetPoll: %v", err)
	}
	if afterSame.TotalVoters != 1 || afterSame.TotalVotes != 2 || afterSame.Options[0].VoteCount != 1 || afterSame.Options[1].VoteCount != 1 {
		t.Fatalf("poll tallies corrupted after double-vote race: %+v", afterSame)
	}

	// Anonymous poll strictly blocks ListPollVoters with api.ErrPollAnonymous.
	if _, _, err := st.ListPollVoters(ctx, poll.PollID, 1, 20); !errors.Is(err, api.ErrPollAnonymous) {
		t.Fatalf("expected ErrPollAnonymous, got %v", err)
	}

	// 2. 15 distinct users vote concurrently on opt_c.
	const distinctVoters = 15
	var multiWins atomic.Int32
	start2 := make(chan struct{})
	for i := 0; i < distinctVoters; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start2
			_, _, vErr := st.CastPollVote(ctx, api.CastVoteInput{
				PollID:    poll.PollID,
				AccountID: fmt.Sprintf("voter-%d", idx),
				UID:       int64(200 + idx),
				OptionIDs: []string{"opt_c"},
				Now:       now + 2000,
			})
			if vErr == nil {
				multiWins.Add(1)
			}
		}(i)
	}
	close(start2)
	wg.Wait()

	if multiWins.Load() != distinctVoters {
		t.Fatalf("distinct voter wins = %d, want %d", multiWins.Load(), distinctVoters)
	}
	finalPoll, err := st.GetPoll(ctx, poll.PollID)
	if err != nil {
		t.Fatalf("GetPoll final: %v", err)
	}
	if finalPoll.TotalVoters != 1+distinctVoters || finalPoll.Options[2].VoteCount != distinctVoters {
		t.Fatalf("unexpected final tallies: %+v", finalPoll)
	}
	verifyIndexes(t)
}

func TestConcurrentEventRegistrationQuotaZeroOversell(t *testing.T) {
	st, _ := setupDatastore(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC).UnixMilli()

	const quota = 5
	const racers = 25

	form, err := st.CreateForm(ctx, api.CreateFormInput{
		OwnerAccountID: "organizer-1",
		OwnerUID:       1,
		Kind:           api.FormKindEventRegistration,
		Title:          "Limited Seat Concert",
		Questions: []api.FormQuestion{
			{QuestionID: "seat", Type: api.QuestionTypeText, Label: "Seat Pref", Required: true},
			{QuestionID: "ticket", Type: api.QuestionTypeFile, Label: "ID Proof"},
		},
		MaxQuota:   quota,
		OnePerUser: true,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("CreateForm: %v", err)
	}

	var succeeded, exhausted, unexpected atomic.Int32
	var winnersMu sync.Mutex
	var winnerIDs []string
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			acc := fmt.Sprintf("attendee-%d", idx)
			_, _, sErr := st.SubmitForm(ctx, api.SubmitFormInput{
				FormID:    form.FormID,
				AccountID: acc,
				UID:       int64(1000 + idx),
				Answers: map[string]any{
					"seat":   "front",
					"ticket": fmt.Sprintf("uploads/%s/id.png", acc),
				},
				Now: now + 1000,
			})
			switch {
			case sErr == nil:
				succeeded.Add(1)
				winnersMu.Lock()
				winnerIDs = append(winnerIDs, acc)
				winnersMu.Unlock()
			case errors.Is(sErr, api.ErrQuotaExhausted):
				exhausted.Add(1)
			default:
				unexpected.Add(1)
				t.Errorf("unexpected submit err for %s: %v", acc, sErr)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if succeeded.Load() != quota || exhausted.Load() != racers-quota || unexpected.Load() != 0 {
		t.Fatalf("quota race failed: succeeded=%d exhausted=%d unexpected=%d", succeeded.Load(), exhausted.Load(), unexpected.Load())
	}

	snap, err := st.GetForm(ctx, form.FormID)
	if err != nil {
		t.Fatalf("GetForm: %v", err)
	}
	if snap.RegisteredCount != quota {
		t.Fatalf("registeredCount = %d, want %d (ZERO OVERSELL)", snap.RegisteredCount, quota)
	}

	// One winner cancels -> registeredCount drops to 4 -> a 26th attendee can register -> back to 5!
	afterCancel, canceledSub, err := st.CancelFormSubmission(ctx, form.FormID, winnerIDs[0], now+5000)
	if err != nil || canceledSub.Status != api.SubmissionStatusCanceled || afterCancel.RegisteredCount != quota-1 {
		t.Fatalf("CancelFormSubmission: form=%+v sub=%+v err=%v", afterCancel, canceledSub, err)
	}

	afterReplacement, _, err := st.SubmitForm(ctx, api.SubmitFormInput{
		FormID:    form.FormID,
		AccountID: "attendee-replacement",
		UID:       9999,
		Answers:   map[string]any{"seat": "balcony"},
		Now:       now + 6000,
	})
	if err != nil || afterReplacement.RegisteredCount != quota {
		t.Fatalf("replacement submit after cancel: form=%+v err=%v", afterReplacement, err)
	}

	// Duplicate submission by an already-registered attendee fails with ErrFormAlreadySubmitted without leaking quota.
	// Raise quota to 10 first so the unique index (not quota exhaustion) is exercised.
	newQuota := int64(10)
	if _, err := st.PatchForm(ctx, api.PatchFormInput{
		FormID: form.FormID, ActorAccountID: "organizer-1", MaxQuota: &newQuota, Now: now + 7000,
	}); err != nil {
		t.Fatalf("PatchForm raise quota: %v", err)
	}
	if _, _, err := st.SubmitForm(ctx, api.SubmitFormInput{
		FormID:    form.FormID,
		AccountID: "attendee-replacement",
		UID:       9999,
		Answers:   map[string]any{"seat": "dup"},
		Now:       now + 8000,
	}); !errors.Is(err, api.ErrFormAlreadySubmitted) {
		t.Fatalf("expected ErrFormAlreadySubmitted, got %v", err)
	}
	afterDup, err := st.GetForm(ctx, form.FormID)
	if err != nil || afterDup.RegisteredCount != quota {
		t.Fatalf("quota leaked after duplicate submission rollback: registeredCount=%d want=%d", afterDup.RegisteredCount, quota)
	}
}

func TestDebateStanceSwapRemixCycleAndAssetInventory(t *testing.T) {
	st, _ := setupDatastore(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC).UnixMilli()

	// 1. Debate stance cooldown + concurrent 16-user picks + atomic swap.
	debate, err := st.CreateDebate(ctx, api.CreateDebateInput{
		CreatorAccountID: "host-1",
		CreatorUID:       1,
		Title:            "Sub vs Dub",
		RedLabel:         "Sub",
		BlueLabel:        "Dub",
		Now:              now,
	})
	if err != nil {
		t.Fatalf("CreateDebate: %v", err)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			stance := api.StanceRed
			if idx%2 == 1 {
				stance = api.StanceBlue
			}
			if _, pErr := st.PickDebateStance(ctx, api.PickStanceInput{
				DebateID:        debate.DebateID,
				AccountID:       fmt.Sprintf("debater-%d", idx),
				UID:             int64(300 + idx),
				Stance:          stance,
				CooldownMinutes: 30,
				Now:             now + 1000,
			}); pErr != nil {
				t.Errorf("PickDebateStance(%d): %v", idx, pErr)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	afterPicks, err := st.GetDebate(ctx, debate.DebateID)
	if err != nil || afterPicks.RedCount != 8 || afterPicks.BlueCount != 8 {
		t.Fatalf("expected 8 red & 8 blue, got %+v err=%v", afterPicks, err)
	}

	// Debater-0 (red) blocked during 30m cooldown, succeeds at +31m -> red=7, blue=9.
	if _, err := st.PickDebateStance(ctx, api.PickStanceInput{
		DebateID: debate.DebateID, AccountID: "debater-0", UID: 300,
		Stance: api.StanceBlue, CooldownMinutes: 30, Now: now + 10*60*1000,
	}); !errors.Is(err, api.ErrDebateSwitchCooldown) {
		t.Fatalf("expected ErrDebateSwitchCooldown, got %v", err)
	}
	swapped, err := st.PickDebateStance(ctx, api.PickStanceInput{
		DebateID: debate.DebateID, AccountID: "debater-0", UID: 300,
		Stance: api.StanceBlue, CooldownMinutes: 30, Now: now + 31*60*1000,
	})
	if err != nil || !swapped.Switched || swapped.Debate.RedCount != 7 || swapped.Debate.BlueCount != 9 {
		t.Fatalf("unexpected swap result: %+v err=%v", swapped, err)
	}

	// 2. Remix graph: A -> B -> C -> D, O(1) cycle rejection A -> D, depth cap, lineage, bounded BFS tree, detach middle node B.
	if _, err := st.CreateRemix(ctx, api.CreateRemixInput{
		WorkKind: "video", WorkID: "B", ParentKind: "video", ParentID: "A",
		RemixType: api.RemixTypeCover, AuthorAccountID: "u-b", AuthorUID: 2, MaxRemixDepth: 3, Now: now,
	}); err != nil {
		t.Fatalf("CreateRemix B->A: %v", err)
	}
	if _, err := st.CreateRemix(ctx, api.CreateRemixInput{
		WorkKind: "video", WorkID: "C", ParentKind: "video", ParentID: "B",
		RemixType: api.RemixTypeRelay, AuthorAccountID: "u-c", AuthorUID: 3, MaxRemixDepth: 3, Now: now + 1,
	}); err != nil {
		t.Fatalf("CreateRemix C->B: %v", err)
	}
	if _, err := st.CreateRemix(ctx, api.CreateRemixInput{
		WorkKind: "video", WorkID: "D", ParentKind: "video", ParentID: "C",
		RemixType: api.RemixTypeAdaptation, AuthorAccountID: "u-d", AuthorUID: 4, MaxRemixDepth: 3, Now: now + 2,
	}); err != nil {
		t.Fatalf("CreateRemix D->C: %v", err)
	}
	// Depth 4 exceeds MaxRemixDepth=3.
	if _, err := st.CreateRemix(ctx, api.CreateRemixInput{
		WorkKind: "video", WorkID: "E", ParentKind: "video", ParentID: "D",
		RemixType: api.RemixTypeResponse, AuthorAccountID: "u-e", AuthorUID: 5, MaxRemixDepth: 3, Now: now + 3,
	}); !errors.Is(err, api.ErrRemixDepthExceeded) {
		t.Fatalf("expected ErrRemixDepthExceeded, got %v", err)
	}
	// Cycle rejection: A -> D!
	if _, err := st.CreateRemix(ctx, api.CreateRemixInput{
		WorkKind: "video", WorkID: "A", ParentKind: "video", ParentID: "D",
		RemixType: api.RemixTypeRelay, AuthorAccountID: "u-a", AuthorUID: 1, MaxRemixDepth: 10, Now: now + 4,
	}); !errors.Is(err, api.ErrRemixCycle) {
		t.Fatalf("expected ErrRemixCycle for A->D, got %v", err)
	}

	lin, err := st.GetRemixLineage(ctx, "video", "C", 10)
	if err != nil || len(lin.Ancestors) != 2 || lin.Ancestors[0].WorkID != "A" || lin.Ancestors[1].WorkID != "B" || len(lin.Children) != 1 || lin.Children[0].WorkID != "D" {
		t.Fatalf("unexpected lineage for C: %+v err=%v", lin, err)
	}

	tree, err := st.GetRemixTree(ctx, "video", "A", 2, 10)
	if err != nil || len(tree.Nodes) != 2 || !tree.Truncated {
		t.Fatalf("expected depth-2 truncated tree (B, C), got %+v err=%v", tree, err)
	}

	// Unlink middle node B -> C and D re-root under B, A.childCount drops to 0.
	if err := st.DeleteRemix(ctx, "video", "B", "u-b", false, now+10); err != nil {
		t.Fatalf("DeleteRemix B: %v", err)
	}
	linD, err := st.GetRemixLineage(ctx, "video", "D", 10)
	if err != nil || linD.Node.RootID != "B" || linD.Node.Depth != 2 {
		t.Fatalf("expected D re-rooted under B at depth 2, got %+v err=%v", linD, err)
	}

	// 3. AssetReader (assets.uses@1), SearchLocal, ExportAccountData & CleanupAccountData.
	poll, _ := st.CreatePoll(ctx, api.CreatePollInput{
		CreatorAccountID: "asset-owner", CreatorUID: 77, Title: "Asset Poll",
		SelectionMode: api.SelectionModeSingle, MinChoices: 1, MaxChoices: 1,
		Options: []api.PollOption{{OptionID: "1", Text: "Pic", ImageKey: "uploads/asset-owner/p1.png"}, {OptionID: "2", Text: "Text"}},
		Now:     now,
	})
	form, _ := st.CreateForm(ctx, api.CreateFormInput{
		OwnerAccountID: "asset-owner", OwnerUID: 77, Kind: api.FormKindQuestionnaire, Title: "Asset Form",
		Questions: []api.FormQuestion{{QuestionID: "f", Type: api.QuestionTypeFile, Label: "File"}}, Now: now,
	})
	_, _, _ = st.SubmitForm(ctx, api.SubmitFormInput{
		FormID: form.FormID, AccountID: "asset-owner", UID: 77,
		Answers: map[string]any{"f": "uploads/asset-owner/sub-file.pdf"}, Now: now,
	})
	exp, _ := st.CreateFormExport(ctx, form.FormID, "asset-owner", now)
	_ = st.CompleteFormExport(ctx, exp.ExportID, "form-exports/asset-owner/"+exp.ExportID+".csv", "text/csv; charset=utf-8", 1, 128, now)

	var uses []media.Use
	err = (AssetReader{Store: st.Store}).AssetUses(ctx, 10, func(page media.Page) error {
		uses = append(uses, page.Uses...)
		return nil
	})
	if err != nil || len(uses) != 3 {
		t.Fatalf("expected 3 asset uses (poll image + submission file + csv export), got %d (%+v) err=%v", len(uses), uses, err)
	}

	hits, err := st.SearchLocal(ctx, "poll", content.SearchFallbackQuery{Keyword: "Asset"})
	if err != nil || len(hits) != 1 || hits[0].ID != poll.PollID {
		t.Fatalf("SearchLocal poll: %+v err=%v", hits, err)
	}

	bundle, err := st.ExportAccountData(ctx, "asset-owner")
	if err != nil || len(bundle.Polls) != 1 || len(bundle.Forms) != 1 || len(bundle.FormSubmissions) != 1 {
		t.Fatalf("ExportAccountData: %+v err=%v", bundle, err)
	}
	if err := st.CleanupAccountData(ctx, "asset-owner"); err != nil {
		t.Fatalf("CleanupAccountData: %v", err)
	}
	afterCleanup, err := st.ExportAccountData(ctx, "asset-owner")
	if err != nil || len(afterCleanup.Polls) != 0 || len(afterCleanup.FormSubmissions) != 0 {
		t.Fatalf("expected anonymized account data after cleanup, got %+v err=%v", afterCleanup, err)
	}
}
