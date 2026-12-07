package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type mongoTx struct{ client *mongo.Client }

func (t mongoTx) Within(ctx context.Context, fn func(context.Context) error) error {
	sess, err := t.client.StartSession()
	if err != nil {
		return err
	}
	defer sess.EndSession(ctx)
	_, err = sess.WithTransaction(ctx, func(txCtx context.Context) (any, error) {
		return nil, fn(txCtx)
	})
	return err
}

func newTestStore(t *testing.T, deps Dependencies) (context.Context, *mongo.Database, *GrowthStore) {
	t.Helper()
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	if err := EnsureIndexes(ctx, db); err != nil {
		t.Fatalf("EnsureIndexes failed: %v", err)
	}
	conn := docconn.New(func() *mongo.Database { return db })
	st, err := New(conn, mongoTx{client: db.Client()}, deps)
	if err != nil {
		t.Fatalf("New GrowthStore failed: %v", err)
	}
	return ctx, db, st
}

func TestMongoStoreDoubleEntryCoinConcurrentOverdraftAndIdempotency(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC).UnixMilli()

	// Credit 10 coins with idempotency key; repeated credit must be idempotent.
	c1, err := st.Credit(ctx, api.CoinTransferInput{
		AccountID:      "racer-coin",
		Amount:         10,
		Reason:         api.CoinReasonAdminGrant,
		RefKind:        "seed",
		RefID:          "s1",
		IdempotencyKey: "seed-10",
		Now:            now,
	})
	if err != nil || c1.BalanceAfter != 10 || c1.Idempotent {
		t.Fatalf("unexpected c1: %+v err=%v", c1, err)
	}
	c2, err := st.Credit(ctx, api.CoinTransferInput{
		AccountID:      "racer-coin",
		Amount:         10,
		Reason:         api.CoinReasonAdminGrant,
		RefKind:        "seed",
		RefID:          "s1",
		IdempotencyKey: "seed-10",
		Now:            now + 1000,
	})
	if err != nil || !c2.Idempotent || c2.BalanceAfter != 10 {
		t.Fatalf("expected idempotent credit replay, got %+v err=%v", c2, err)
	}

	// Fire 8 concurrent debits of 4 coins each against balance=10 -> strictly 2 succeed (8 spent), 6 rejected!
	var okCount, insuffCount atomic.Int64
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, debErr := st.Debit(ctx, api.CoinTransferInput{
				AccountID:      "racer-coin",
				Amount:         4,
				Reason:         api.CoinReasonBounty,
				RefKind:        "bounty",
				RefID:          fmt.Sprintf("b-%d", idx),
				IdempotencyKey: fmt.Sprintf("race-deb-%d", idx),
				Now:            now + 2000 + int64(idx),
			})
			switch {
			case debErr == nil:
				okCount.Add(1)
			case errors.Is(debErr, api.ErrInsufficientCoins):
				insuffCount.Add(1)
			default:
				t.Errorf("unexpected debit error: %v", debErr)
			}
		}(i)
	}
	wg.Wait()
	if okCount.Load() != 2 || insuffCount.Load() != 6 {
		t.Fatalf("overdraft invariant broken: ok=%d insufficient=%d", okCount.Load(), insuffCount.Load())
	}
	bal, err := st.GetBalance(ctx, "racer-coin")
	if err != nil || bal.Balance != 2 || bal.TotalCredited != 10 || bal.TotalDebited != 8 || bal.Version != 3 {
		t.Fatalf("unexpected final coin balance: %+v err=%v", bal, err)
	}
}

func TestMongoStoreEndToEndAllSixItemsAndLifecycle(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	day1 := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC).UnixMilli()
	day3 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC).UnixMilli()

	// 1. EXP daily cap & LV0 -> LV1 promotion.
	for i := range 4 {
		res, err := st.AwardExp(ctx, "acct-1", api.ExpActionWatch, fmt.Sprintf("vid-%d", i), day3)
		if err != nil {
			t.Fatalf("AwardExp %d failed: %v", i, err)
		}
		if i < 2 && res.Awarded != 5 {
			t.Fatalf("expected 5 EXP on watch %d, got %+v", i, res)
		}
		if i >= 2 && (!res.Capped || res.Awarded != 0) {
			t.Fatalf("expected capped on watch %d, got %+v", i, res)
		}
	}
	adj, err := st.AdminAdjustExp(ctx, api.AdminAdjustExpInput{
		TargetAccountID: "acct-1", TargetUID: 1001, Delta: 1500, Reason: "level boost", AdminAccountID: "admin-1", Now: day3,
	})
	if err != nil || adj.Level != 3 || adj.TotalExp != 1510 {
		t.Fatalf("unexpected admin adjust: %+v err=%v", adj, err)
	}

	// 2. Quiz create, submit, promote formal member, reject replay.
	q, err := st.CreateQuizQuestion(ctx, api.CreateQuizQuestionInput{
		Category: api.QuizCategoryFormalMember, Prompt: "2+2?", Options: []string{"3", "4"}, CorrectIndex: 1, Difficulty: api.QuizDifficultyEasy, Active: true, Now: day3,
	})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := st.CreateQuizSession(ctx, "acct-1", 1001, api.QuizCategoryFormalMember, day3)
	if err != nil || len(sess.Questions) != 1 {
		t.Fatalf("CreateQuizSession failed: %+v err=%v", sess, err)
	}
	sub, err := st.SubmitQuizSession(ctx, api.SubmitQuizInput{
		SessionID: sess.SessionID, AccountID: "acct-1", UID: 1001,
		Answers: []api.QuizAnswerSubmission{{QuestionID: q.QuestionID, SelectedIndex: 1}},
		Now:     day3 + 5000,
	})
	if err != nil || !sub.Session.Passed || !sub.PromotedFormal || sub.ExpAwarded != 100 {
		t.Fatalf("unexpected quiz submit: %+v err=%v", sub, err)
	}
	if _, err := st.SubmitQuizSession(ctx, api.SubmitQuizInput{
		SessionID: sess.SessionID, AccountID: "acct-1", UID: 1001, Now: day3 + 6000,
	}); !errors.Is(err, api.ErrQuizAlreadySubmitted) {
		t.Fatalf("expected ErrQuizAlreadySubmitted on replay, got %v", err)
	}

	// 3. Check-in day 1 + day 3 + spend for retroactive card + repair day 2 -> streak=3!
	if _, err := st.CheckIn(ctx, "acct-1", 1001, day1); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CheckIn(ctx, "acct-1", 1001, day3); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Credit(ctx, api.CoinTransferInput{
		AccountID: "acct-1", Amount: 20, Reason: api.CoinReasonAdminGrant, IdempotencyKey: "seed-retro", Now: day3,
	}); err != nil {
		t.Fatal(err)
	}
	spend, err := st.SpendCoins(ctx, api.SpendCoinsInput{
		AccountID: "acct-1", UID: 1001, Reason: api.CoinReasonRetroactiveCard, IdempotencyKey: "buy-card-1", Now: day3 + 1000,
	})
	if err != nil || spend.RetroactiveCards != 1 {
		t.Fatalf("unexpected spend for retro card: %+v err=%v", spend, err)
	}
	retro, err := st.RetroactiveCheckIn(ctx, api.RetroactiveCheckinInput{
		AccountID: "acct-1", UID: 1001, DayKey: "2026-12-06", PaymentMethod: api.RetroPayCard, Now: day3 + 2000,
	})
	if err != nil || retro.CurrentStreak != 3 || retro.RetroactiveCards != 0 || retro.PaidWith != api.RetroPayCard {
		t.Fatalf("unexpected retroactive repair: %+v err=%v", retro, err)
	}

	// 4. Tasks: create, progress, claim once, reject double claim.
	tDef, err := st.CreateTaskDef(ctx, api.CreateTaskDefInput{
		Kind: api.TaskKindDaily, Title: "Watch 1 video", ActionKey: "watch", TargetCount: 1, ExpReward: 20, CoinReward: 2, Active: true, Now: day3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.RecordTaskProgress(ctx, api.RecordTaskProgressInput{AccountID: "acct-1", ActionKey: "watch", Delta: 1, Now: day3}); err != nil {
		t.Fatal(err)
	}
	claimed, err := st.ClaimTaskReward(ctx, "acct-1", 1001, tDef.TaskID, day3)
	if err != nil || claimed.ExpAwarded != 20 || claimed.CoinsAwarded != 2 {
		t.Fatalf("unexpected task claim: %+v err=%v", claimed, err)
	}
	if _, err := st.ClaimTaskReward(ctx, "acct-1", 1001, tDef.TaskID, day3); !errors.Is(err, api.ErrTaskAlreadyClaimed) {
		t.Fatalf("expected ErrTaskAlreadyClaimed, got %v", err)
	}

	// 5. Fanclub create, join, intimacy cap, equip, batch hydrate.
	if _, err := st.CreateFanclub(ctx, api.CreateFanclubInput{
		CreatorAccountID: "creator-1", CreatorUID: 2001, MedalName: "Star", Now: day3,
	}); err != nil {
		t.Fatal(err)
	}
	if _, joined, err := st.JoinFanclub(ctx, "creator-1", "acct-1", 1001, day3); err != nil || !joined {
		t.Fatalf("JoinFanclub failed: joined=%v err=%v", joined, err)
	}
	intim, err := st.RecordIntimacy(ctx, api.RecordIntimacyInput{
		CreatorAccountID: "creator-1", MemberAccountID: "acct-1", Amount: 2000, Now: day3,
	})
	if err != nil || intim.Added != 1500 || !intim.Capped || intim.Level < 2 {
		t.Fatalf("unexpected intimacy result: %+v err=%v", intim, err)
	}
	medals, err := st.BatchEquippedMedals(ctx, []string{"acct-1"})
	if err != nil || medals["acct-1"].MedalName != "Star" || !medals["acct-1"].Active {
		t.Fatalf("unexpected batch medals: %+v err=%v", medals, err)
	}

	// 6. Annual report snapshot & immutability.
	rep1, created, err := st.GenerateAnnualReportSnapshot(ctx, "acct-1", 1001, 2026, day3+10000)
	if err != nil || !created || rep1.CheckinDays != 3 || rep1.LongestStreak != 3 || rep1.QuizzesPassed != 1 || rep1.FanclubsJoined != 1 {
		t.Fatalf("unexpected annual report: %+v created=%v err=%v", rep1, created, err)
	}
	rep2, created2, err := st.GenerateAnnualReportSnapshot(ctx, "acct-1", 1001, 2026, day3+99000)
	if err != nil || created2 || rep2.GeneratedAt != rep1.GeneratedAt {
		t.Fatalf("expected immutable snapshot on second call, got rep2=%+v created=%v err=%v", rep2, created2, err)
	}

	// 7. Export & Cleanup.
	expBundle, err := st.ExportAccountData(ctx, "acct-1")
	if err != nil || expBundle.Account == nil || len(expBundle.AnnualReports) != 1 || len(expBundle.JoinedClubs) != 1 {
		t.Fatalf("unexpected export bundle: %+v err=%v", expBundle, err)
	}
	if err := st.CleanupAccountData(ctx, "acct-1"); err != nil {
		t.Fatalf("CleanupAccountData failed: %v", err)
	}
	clubAfter, _, err := st.GetFanclubByCreator(ctx, "creator-1", "", day3)
	if err != nil || clubAfter.MemberCount != 0 {
		t.Fatalf("expected creator fanclub memberCount=0 after cleanup, got %+v err=%v", clubAfter, err)
	}
	_ = ledger.UTCDateString(day3)
}
