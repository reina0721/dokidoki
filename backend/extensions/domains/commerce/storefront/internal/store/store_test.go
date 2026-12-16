package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	storemaint "github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type capturedEvent struct {
	Event eventbus.Event
	InTx  bool
}

type captureEvents struct {
	mu      sync.Mutex
	items   []capturedEvent
	failOn  string
	failErr error
}

func (c *captureEvents) Publish(ctx context.Context, ev eventbus.Event) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failOn != "" && ev.Topic == c.failOn {
		return c.failErr
	}
	c.items = append(c.items, capturedEvent{
		Event: ev,
		InTx:  transaction.OwnerFrom(ctx) != "",
	})
	return nil
}

func (c *captureEvents) count(topic string) (total int, allInTx bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	allInTx = true
	for _, it := range c.items {
		if it.Event.Topic == topic {
			total++
			if !it.InTx {
				allInTx = false
			}
		}
	}
	return total, allInTx
}

// --- Test Doubles for Consumed Cross-Leaf Ports ---

type fakeSettlement struct {
	mu       sync.Mutex
	balances map[string]int64
	charges  []api.ChargeBuyerInput
	byIdem   map[string]api.SettlementResult
	failNext error
	onCharge func(api.ChargeBuyerInput)
	txSeq    int64
}

func newFakeSettlement(initial map[string]int64) *fakeSettlement {
	b := make(map[string]int64, len(initial))
	for k, v := range initial {
		b[k] = v
	}
	return &fakeSettlement{
		balances: b,
		byIdem:   map[string]api.SettlementResult{},
	}
}

func (f *fakeSettlement) ChargeBuyer(_ context.Context, in api.ChargeBuyerInput) (api.SettlementResult, error) {
	f.mu.Lock()
	hook := f.onCharge
	f.mu.Unlock()
	if hook != nil {
		hook(in)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failNext != nil {
		err := f.failNext
		f.failNext = nil
		return api.SettlementResult{}, err
	}
	if in.IdempotencyKey != "" {
		if prev, ok := f.byIdem[in.IdempotencyKey]; ok {
			prev.Idempotent = true
			return prev, nil
		}
	}
	if len(in.ExtraSplit) > 0 {
		var splitSum int64
		for _, leg := range in.ExtraSplit {
			if leg.RecipientAccountID == "" || leg.AmountCents <= 0 {
				return api.SettlementResult{}, errors.New("invalid split rules")
			}
			splitSum += leg.AmountCents
		}
		netCents := in.AmountCents - (in.AmountCents*int64(in.CommissionBps))/10000
		if splitSum != netCents {
			return api.SettlementResult{}, fmt.Errorf("extra split sum %d != netCents %d", splitSum, netCents)
		}
	}
	bal := f.balances[in.BuyerAccountID]
	if bal < in.AmountCents {
		return api.SettlementResult{}, errors.New("insufficient wallet balance")
	}
	f.balances[in.BuyerAccountID] = bal - in.AmountCents
	f.txSeq++
	res := api.SettlementResult{
		TxID:              fmt.Sprintf("tx-%04d", f.txSeq),
		OrderID:           in.OrderID,
		Status:            "settled",
		GrossCents:        in.AmountCents,
		Currency:          in.Currency,
		BuyerBalanceAfter: f.balances[in.BuyerAccountID],
		SplitApplied:      len(in.ExtraSplit) > 0,
	}
	f.charges = append(f.charges, in)
	if in.IdempotencyKey != "" {
		f.byIdem[in.IdempotencyKey] = res
	}
	return res, nil
}

func (f *fakeSettlement) FreezeEscrow(_ context.Context, _ api.EscrowFreezeInput) (api.SettlementResult, error) {
	return api.SettlementResult{}, nil
}
func (f *fakeSettlement) ReleaseEscrow(_ context.Context, _ api.EscrowReleaseInput) (api.SettlementResult, error) {
	return api.SettlementResult{}, nil
}
func (f *fakeSettlement) RefundEscrow(_ context.Context, _ api.EscrowRefundInput) (api.SettlementResult, error) {
	return api.SettlementResult{}, nil
}
func (f *fakeSettlement) GetWalletBalance(_ context.Context, accountID, _ string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.balances[accountID], nil
}

type fakeCoins struct {
	mu      sync.Mutex
	credits []api.CoinTransferInput
	byIdem  map[string]api.CoinTransferResult
	balance map[string]int64
}

func newFakeCoins() *fakeCoins {
	return &fakeCoins{
		byIdem:  map[string]api.CoinTransferResult{},
		balance: map[string]int64{},
	}
}

func (c *fakeCoins) Credit(_ context.Context, in api.CoinTransferInput) (api.CoinTransferResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if prev, ok := c.byIdem[in.IdempotencyKey]; ok {
		prev.Idempotent = true
		return prev, nil
	}
	c.balance[in.AccountID] += in.Amount
	res := api.CoinTransferResult{
		EntryID:      "coin-e-" + in.IdempotencyKey,
		TxID:         "coin-tx-" + in.IdempotencyKey,
		BalanceAfter: c.balance[in.AccountID],
	}
	c.credits = append(c.credits, in)
	c.byIdem[in.IdempotencyKey] = res
	return res, nil
}

func (c *fakeCoins) Debit(_ context.Context, _ api.CoinTransferInput) (api.CoinTransferResult, error) {
	return api.CoinTransferResult{}, nil
}

func (c *fakeCoins) GetBalance(_ context.Context, accountID string) (api.CoinBalance, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return api.CoinBalance{AccountID: accountID, Balance: c.balance[accountID]}, nil
}

type fakeDecorations struct {
	mu        sync.Mutex
	catalog   map[string]api.DecorationCatalogSummary
	grants    []api.GrantItemsInput
	failGrant error
}

func (d *fakeDecorations) BatchCatalogItems(_ context.Context, itemIDs []string) (map[string]api.DecorationCatalogSummary, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make(map[string]api.DecorationCatalogSummary, len(itemIDs))
	for _, id := range itemIDs {
		if v, ok := d.catalog[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

func (d *fakeDecorations) GrantItems(_ context.Context, in api.GrantItemsInput) ([]api.DecorationGrantResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.failGrant != nil {
		return nil, d.failGrant
	}
	d.grants = append(d.grants, in)
	out := make([]api.DecorationGrantResult, 0, len(in.ItemIDs))
	var exp int64
	if in.DurationDays > 0 {
		exp = in.Now + int64(in.DurationDays)*24*3600*1000
	}
	for _, id := range in.ItemIDs {
		meta := d.catalog[id]
		out = append(out, api.DecorationGrantResult{
			ItemID:    id,
			Slot:      meta.Slot,
			GrantedAt: in.Now,
			ExpiresAt: exp,
		})
	}
	return out, nil
}

func (d *fakeDecorations) RevokeItems(_ context.Context, _ string, _ []string) (int, error) {
	return 0, nil
}

type fakeJobs struct {
	mu   sync.Mutex
	reqs []jobs.Request
}

func (j *fakeJobs) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.reqs = append(j.reqs, req)
	return fmt.Sprintf("job-%d", len(j.reqs)), nil
}
func (j *fakeJobs) CancelByDedupe(_ context.Context, _ string) error { return nil }
func (j *fakeJobs) GetStatus(_ context.Context, _ string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type fakeObjectStore struct {
	mu       sync.Mutex
	presigns []objectstore.PresignInput
}

func (o *fakeObjectStore) DriverName() string { return "fake" }
func (o *fakeObjectStore) PutObject(_ context.Context, _ objectstore.PutInput) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (o *fakeObjectStore) GetObject(_ context.Context, _ objectstore.GetInput) (objectstore.GetOutput, error) {
	return objectstore.GetOutput{}, nil
}
func (o *fakeObjectStore) HeadObject(_ context.Context, _ string) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (o *fakeObjectStore) DeleteObject(_ context.Context, _ string) error { return nil }
func (o *fakeObjectStore) ListPrefix(_ context.Context, _ string, _ int, _ string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}
func (o *fakeObjectStore) PresignPut(_ context.Context, _ objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (o *fakeObjectStore) PresignGet(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.presigns = append(o.presigns, in)
	return objectstore.PresignGrant{
		URL:       "https://cdn.example/signed/" + in.Key,
		Method:    "GET",
		Headers:   map[string]string{"Cache-Control": "no-store"},
		ExpiresAt: time.Now().Add(in.Expires),
	}, nil
}
func (o *fakeObjectStore) InitMultipart(_ context.Context, _, _ string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, nil
}
func (o *fakeObjectStore) PresignUploadPart(_ context.Context, _, _ string, _ int32, _ time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (o *fakeObjectStore) CompleteMultipart(_ context.Context, _, _ string, _ []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (o *fakeObjectStore) AbortMultipart(_ context.Context, _, _ string) error { return nil }

func newTestStore(t *testing.T, deps store.Dependencies) (context.Context, datastore.Store, *store.StorefrontStore) {
	t.Helper()
	ds := datastoretest.NewStore(t, "domains.storefront", store.Schema())
	st, err := store.New(ds, deps)
	if err != nil {
		t.Fatalf("New StorefrontStore failed: %v", err)
	}
	return t.Context(), ds, st
}

// --- Test 1: VIP State Machine, Grace Period, Renewal & Monthly Coin/Coupon Idempotent Dispatch ---

func TestMongoStoreVIPStateMachineGraceAndMonthlyBenefits(t *testing.T) {
	settle := newFakeSettlement(map[string]int64{
		"vip-auto-ok":   10000,
		"vip-auto-fail": 2500, // enough for initial subscribe, not enough for renewal
		"vip-cancel":    5000,
	})
	coins := newFakeCoins()
	ctx, _, st := newTestStore(t, store.Dependencies{
		Settlement: settle,
		Coins:      coins,
	})

	dec1 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).UnixMilli()
	plan, err := st.CreateVIPPlan(ctx, api.CreateVIPPlanInput{
		PlanID:             "vip-monthly",
		Name:               "Monthly VIP",
		BillingMonths:      1,
		PriceCents:         2500,
		Currency:           "CNY",
		MonthlyCoins:       5,
		MonthlyCouponCents: 500,
		Active:             true,
		Now:                dec1,
	})
	if err != nil || plan.PlanID != "vip-monthly" {
		t.Fatalf("CreateVIPPlan failed: %+v err=%v", plan, err)
	}

	// Subscribe vip-auto-ok with idempotency key; replay must be idempotent.
	sub1, err := st.SubscribeVIP(ctx, api.SubscribeVIPInput{
		AccountID:      "vip-auto-ok",
		PlanID:         "vip-monthly",
		AutoRenew:      true,
		IdempotencyKey: "sub-idem-1",
		Now:            dec1,
	})
	if err != nil || sub1.Subscription.Status != api.VIPStatusActive || sub1.Subscription.LastBenefitMonth != "2026-12" {
		t.Fatalf("unexpected sub1: %+v err=%v", sub1, err)
	}
	sub1Replay, err := st.SubscribeVIP(ctx, api.SubscribeVIPInput{
		AccountID:      "vip-auto-ok",
		PlanID:         "vip-monthly",
		AutoRenew:      true,
		IdempotencyKey: "sub-idem-1",
		Now:            dec1 + 5000,
	})
	if err != nil || !sub1Replay.Idempotent || sub1Replay.Subscription.CurrentPeriodEnd != sub1.Subscription.CurrentPeriodEnd {
		t.Fatalf("expected idempotent replay, got %+v err=%v", sub1Replay, err)
	}

	// Verify immediate monthly coin grant (reason = vip_monthly_grant) + coupon issued once.
	bal, _ := coins.GetBalance(ctx, "vip-auto-ok")
	if bal.Balance != 5 || len(coins.credits) != 1 || coins.credits[0].Reason != "vip_monthly_grant" {
		t.Fatalf("expected 5 monthly VIP coins with vip_monthly_grant reason, got bal=%d credits=%+v", bal.Balance, coins.credits)
	}
	coupons, totalCoupons, err := st.ListCoupons(ctx, api.ListCouponsQuery{AccountID: "vip-auto-ok", Status: "available", Now: dec1})
	if err != nil || totalCoupons != 1 || coupons[0].AmountCents != 500 || coupons[0].MonthKey != "2026-12" {
		t.Fatalf("expected 1 Dec coupon (500 cents), got total=%d coupons=%+v err=%v", totalCoupons, coupons, err)
	}

	// Running sweep again in Dec 2026 must NOT duplicate coins or coupons.
	sweepSameMonth, err := st.SweepVIPSubscriptions(ctx, dec1+2*24*3600*1000)
	if err != nil || sweepSameMonth.BenefitsDispatched != 0 {
		t.Fatalf("expected 0 duplicate benefits in same month, got %+v err=%v", sweepSameMonth, err)
	}

	// Subscribe vip-auto-fail & vip-cancel.
	if _, err := st.SubscribeVIP(ctx, api.SubscribeVIPInput{
		AccountID: "vip-auto-fail",
		PlanID:    "vip-monthly",
		AutoRenew: true,
		Now:       dec1,
	}); err != nil {
		t.Fatalf("subscribe vip-auto-fail: %v", err)
	}
	if _, err := st.SubscribeVIP(ctx, api.SubscribeVIPInput{
		AccountID: "vip-cancel",
		PlanID:    "vip-monthly",
		AutoRenew: true,
		Now:       dec1,
	}); err != nil {
		t.Fatalf("subscribe vip-cancel: %v", err)
	}
	canceledSub, err := st.CancelVIP(ctx, api.CancelVIPInput{AccountID: "vip-cancel", Now: dec1 + 3600*1000})
	if err != nil || canceledSub.Status != api.VIPStatusCanceled || canceledSub.AutoRenew {
		t.Fatalf("unexpected canceledSub: %+v err=%v", canceledSub, err)
	}
	// Canceled user remains effective VIP until currentPeriodEnd.
	if ok, _ := st.IsAccountEffectiveVIP(ctx, "vip-cancel", dec1+10*24*3600*1000); !ok {
		t.Fatal("canceled VIP should remain effective before currentPeriodEnd")
	}

	// Advance clock to Jan 2, 2027 (past 1-month period end):
	// - vip-auto-ok auto-renews AND receives 2027-01 coins + coupon!
	// - vip-auto-fail enters grace_period (7 days) and stays effective VIP during grace!
	// - vip-cancel expires!
	jan2 := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC).UnixMilli()
	sweepJan, err := st.SweepVIPSubscriptions(ctx, jan2)
	if err != nil {
		t.Fatalf("SweepVIPSubscriptions(jan2): %v", err)
	}
	if sweepJan.RenewedCount != 1 || sweepJan.EnteredGraceCount != 1 || sweepJan.ExpiredCount != 1 || sweepJan.BenefitsDispatched != 1 {
		t.Fatalf("unexpected jan2 sweep summary: %+v", sweepJan)
	}

	okSub, _, _ := st.GetVIPSubscription(ctx, "vip-auto-ok")
	if okSub.Status != api.VIPStatusActive || okSub.LastBenefitMonth != "2027-01" {
		t.Fatalf("expected renewed active vip-auto-ok with 2027-01 benefits, got %+v", okSub)
	}
	balJan, _ := coins.GetBalance(ctx, "vip-auto-ok")
	if balJan.Balance != 10 {
		t.Fatalf("expected 10 total coins after Jan monthly grant, got %d", balJan.Balance)
	}

	graceSub, _, _ := st.GetVIPSubscription(ctx, "vip-auto-fail")
	if graceSub.Status != api.VIPStatusGracePeriod || graceSub.GraceEndsAt <= jan2 {
		t.Fatalf("expected vip-auto-fail in grace_period, got %+v", graceSub)
	}
	if eff, _ := st.IsAccountEffectiveVIP(ctx, "vip-auto-fail", jan2+24*3600*1000); !eff {
		t.Fatal("expected vip-auto-fail to remain effective VIP during grace period")
	}

	// Advance clock past graceEndsAt -> expires cleanly.
	jan15 := time.Date(2027, 1, 15, 10, 0, 0, 0, time.UTC).UnixMilli()
	sweepGraceEnd, err := st.SweepVIPSubscriptions(ctx, jan15)
	if err != nil || sweepGraceEnd.ExpiredCount != 1 {
		t.Fatalf("expected grace_period expiration, got %+v err=%v", sweepGraceEnd, err)
	}
	expiredSub, _, _ := st.GetVIPSubscription(ctx, "vip-auto-fail")
	if expiredSub.Status != api.VIPStatusExpired {
		t.Fatalf("expected expired status, got %+v", expiredSub)
	}
	if eff, _ := st.IsAccountEffectiveVIP(ctx, "vip-auto-fail", jan15); eff {
		t.Fatal("expired VIP must not retain VIP privileges")
	}
}

// --- Test 2: Paid Course Trial Previews, Coupon Rollback, Co-Creator Split Passthrough & Learning Progress ---

func TestMongoStorePaidCoursePurchaseCouponRollbackAndProgress(t *testing.T) {
	settle := newFakeSettlement(map[string]int64{
		"learner-vip": 10000,
	})
	coins := newFakeCoins()
	ctx, _, st := newTestStore(t, store.Dependencies{
		Settlement: settle,
		Coins:      coins,
	})
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC).UnixMilli()

	// Seed VIP subscription + monthly coupon (500 cents) for learner-vip.
	_, _ = st.CreateVIPPlan(ctx, api.CreateVIPPlanInput{
		PlanID: "vip-m", Name: "VIP", BillingMonths: 1, PriceCents: 1000, Currency: "CNY",
		MonthlyCoins: 5, MonthlyCouponCents: 500, Active: true, Now: now,
	})
	if _, err := st.SubscribeVIP(ctx, api.SubscribeVIPInput{AccountID: "learner-vip", PlanID: "vip-m", AutoRenew: true, Now: now}); err != nil {
		t.Fatalf("SubscribeVIP: %v", err)
	}
	coupons, _, _ := st.ListCoupons(ctx, api.ListCouponsQuery{AccountID: "learner-vip", Status: "available", Now: now})
	if len(coupons) != 1 {
		t.Fatalf("expected 1 coupon, got %d", len(coupons))
	}
	couponID := coupons[0].CouponID

	// Creator creates a published video course (regular 3000, VIP 2000) with 3 chapters (1 trial, 2 locked).
	course, err := st.CreatePaidOffering(ctx, api.CreatePaidOfferingInput{
		CreatorAccountID: "creator-1",
		CreatorUID:       1001,
		Kind:             api.OfferingKindVideoCourse,
		Title:            "Go Distributed Systems",
		Summary:          "Deep dive into microkernels",
		CoverKey:         "commerce-cover/c1/course.png",
		PriceCents:       3000,
		VIPPriceCents:    2000,
		Currency:         "CNY",
		Status:           api.OfferingStatusPublished,
		Chapters: []api.CourseChapter{
			{ChapterID: "ch-1", Title: "Intro (Free Trial)", TargetKind: api.ChapterTargetVideo, TargetID: "vid-primary-001", SortOrder: 1, IsTrialPreview: true, DurationSeconds: 300},
			{ChapterID: "ch-2", Title: "Consensus", TargetKind: api.ChapterTargetVideo, TargetID: "vid-002", SortOrder: 2, IsTrialPreview: false, DurationSeconds: 1200},
			{ChapterID: "ch-3", Title: "Storage Engines", TargetKind: api.ChapterTargetVideo, TargetID: "vid-003", SortOrder: 3, IsTrialPreview: false, DurationSeconds: 1500},
		},
		Now: now,
	})
	if err != nil {
		t.Fatalf("CreatePaidOffering: %v", err)
	}

	// Unowned learner can save progress on trial chapter ch-1, but NOT locked chapter ch-2.
	pTrial, err := st.UpdateCourseProgress(ctx, api.UpdateCourseProgressInput{
		AccountID: "learner-vip", OfferingID: course.OfferingID, ChapterID: "ch-1", PositionSeconds: 300, Completed: true, Now: now,
	})
	if err != nil || pTrial.CompletionPercent != 33 {
		t.Fatalf("trial progress failed: %+v err=%v", pTrial, err)
	}
	if _, err := st.UpdateCourseProgress(ctx, api.UpdateCourseProgressInput{
		AccountID: "learner-vip", OfferingID: course.OfferingID, ChapterID: "ch-2", PositionSeconds: 10, Completed: false, Now: now,
	}); !errors.Is(err, api.ErrOfferingNotOwned) {
		t.Fatalf("expected ErrOfferingNotOwned for locked chapter, got %v", err)
	}

	// Inject transient settlement error -> coupon MUST be rolled back cleanly!
	settle.failNext = errors.New("upstream ledger timeout")
	if _, err := st.PurchasePaidOffering(ctx, api.PurchasePaidOfferingInput{
		BuyerAccountID: "learner-vip", OfferingID: course.OfferingID, CouponID: couponID, IdempotencyKey: "buy-course-fail", Now: now,
	}); !errors.Is(err, api.ErrSettlementFailed) {
		t.Fatalf("expected ErrSettlementFailed, got %v", err)
	}
	availAfterFail, _, _ := st.ListCoupons(ctx, api.ListCouponsQuery{AccountID: "learner-vip", Status: "available", Now: now})
	if len(availAfterFail) != 1 {
		t.Fatalf("coupon was not rolled back after settlement failure! available=%d", len(availAfterFail))
	}

	// Purchase succeeds: VIP price 2000 - coupon 500 = 1500 cents, passing primary WorkKind="video", WorkID="vid-primary-001".
	out, err := st.PurchasePaidOffering(ctx, api.PurchasePaidOfferingInput{
		BuyerAccountID: "learner-vip", OfferingID: course.OfferingID, CouponID: couponID, IdempotencyKey: "buy-course-ok", Now: now,
	})
	if err != nil {
		t.Fatalf("PurchasePaidOffering failed: %v", err)
	}
	if !out.Purchase.VIPDiscountApplied || out.Purchase.GrossPriceCents != 2000 || out.Purchase.CouponDiscountCents != 500 || out.Purchase.PaidCents != 1500 {
		t.Fatalf("unexpected purchase breakdown: %+v", out.Purchase)
	}
	lastCharge := settle.charges[len(settle.charges)-1]
	if lastCharge.WorkKind != "video" || lastCharge.WorkID != "vid-primary-001" || lastCharge.CommissionBps != 1500 || lastCharge.AmountCents != 1500 {
		t.Fatalf("expected primary work passthrough for co-creator splits, got %+v", lastCharge)
	}

	// Complete chapters 2 & 3 -> completion reaches 100%.
	_, _ = st.UpdateCourseProgress(ctx, api.UpdateCourseProgressInput{AccountID: "learner-vip", OfferingID: course.OfferingID, ChapterID: "ch-2", PositionSeconds: 1200, Completed: true, Now: now + 1000})
	pFull, err := st.UpdateCourseProgress(ctx, api.UpdateCourseProgressInput{AccountID: "learner-vip", OfferingID: course.OfferingID, ChapterID: "ch-3", PositionSeconds: 1500, Completed: true, Now: now + 2000})
	if err != nil || pFull.CompletionPercent != 100 || pFull.LastChapterID != "ch-3" {
		t.Fatalf("expected 100%% completion, got %+v err=%v", pFull, err)
	}

	// Deleting purchased offering archives it instead of deleting so buyer retains access.
	deleted, archived, err := st.DeletePaidOffering(ctx, "creator-1", course.OfferingID, now+3000)
	if err != nil || deleted || !archived {
		t.Fatalf("expected archived=true deleted=false for purchased offering, got deleted=%v archived=%v err=%v", deleted, archived, err)
	}
}

// --- Test 3: Decoration Mall Atomic Stock Contention, Co-Brand Split & Transient Grant Retry ---

func TestMongoStoreMallLimitedStockContentionCoBrandSplitAndGrantRetry(t *testing.T) {
	initial := map[string]int64{"buyer-retry": 5000, "buyer-fail": 5000}
	for i := range 12 {
		initial[fmt.Sprintf("racer-%d", i)] = 5000
	}
	settle := newFakeSettlement(initial)
	decos := &fakeDecorations{
		catalog: map[string]api.DecorationCatalogSummary{
			"frame-star":  {ItemID: "frame-star", Slot: "avatar_frame", Name: "Star Frame", Active: true},
			"bubble-star": {ItemID: "bubble-star", Slot: "comment_bubble", Name: "Star Bubble", Active: true},
			"frame-off":   {ItemID: "frame-off", Slot: "avatar_frame", Name: "Disabled", Active: false},
		},
	}
	jobQueue := &fakeJobs{}
	ctx, _, st := newTestStore(t, store.Dependencies{
		Settlement:  settle,
		Decorations: decos,
		Jobs:        jobQueue,
	})
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC).UnixMilli()

	// SKU with inactive decoration item must be rejected before stock deduction.
	badSKU, _ := st.CreateMallSKU(ctx, api.CreateMallSKUInput{
		SKUID: "sku-bad-item", Title: "Broken Bundle", BundleType: api.BundleTypeSet,
		DecorationItemIDs: []string{"frame-star", "frame-off"}, PriceCents: 1000, Currency: "CNY", StockLimit: 5, Active: true, Now: now,
	})
	if _, err := st.PurchaseMallSKU(ctx, api.PurchaseMallSKUInput{BuyerAccountID: "buyer-fail", SKUID: badSKU.SKUID, Now: now}); !errors.Is(err, api.ErrInvalidDecorationItems) {
		t.Fatalf("expected ErrInvalidDecorationItems, got %v", err)
	}

	// Create limited-edition co-branded SKU (stockLimit: 3, 30% co-brand creator split).
	sku, err := st.CreateMallSKU(ctx, api.CreateMallSKUInput{
		SKUID:                   "sku-limited-collab",
		Title:                   "Starlight Collab Set",
		Description:             "Limited 3 copies",
		CoverKey:                "commerce-cover/admin/star.png",
		BundleType:              api.BundleTypeSet,
		DecorationItemIDs:       []string{"frame-star", "bubble-star"},
		GrantDurationDays:       0,
		PriceCents:              1000,
		VIPPriceCents:           800,
		Currency:                "CNY",
		StockLimit:              3,
		CoBrandCreatorAccountID: "creator-collab",
		CoBrandSplitBps:         3000,
		Active:                  true,
		Now:                     now,
	})
	if err != nil {
		t.Fatalf("CreateMallSKU: %v", err)
	}

	// Verify settlement failure rolls stockSold back to 0!
	settle.failNext = errors.New("insufficient wallet balance")
	if _, err := st.PurchaseMallSKU(ctx, api.PurchaseMallSKUInput{BuyerAccountID: "buyer-fail", SKUID: sku.SKUID, Now: now}); !errors.Is(err, api.ErrInsufficientFunds) {
		t.Fatalf("expected ErrInsufficientFunds, got %v", err)
	}
	afterRollback, _, _ := st.GetMallSKU(ctx, sku.SKUID)
	if afterRollback.StockSold != 0 {
		t.Fatalf("expected stockSold rolled back to 0, got %d", afterRollback.StockSold)
	}

	// Fire 12 concurrent buyers racing for stockLimit = 3!
	var okCnt, oosCnt atomic.Int64
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res, pErr := st.PurchaseMallSKU(ctx, api.PurchaseMallSKUInput{
				BuyerAccountID: fmt.Sprintf("racer-%d", idx),
				SKUID:          sku.SKUID,
				IdempotencyKey: fmt.Sprintf("mall-race-%d", idx),
				Now:            now + int64(idx),
			})
			switch {
			case pErr == nil:
				okCnt.Add(1)
				if res.Order.Status != api.MallOrderStatusGranted || res.Order.CoBrandShareCents != 300 || len(res.Order.GrantResults) != 2 {
					t.Errorf("unexpected granted order: %+v", res.Order)
				}
			case errors.Is(pErr, api.ErrOutOfStock):
				oosCnt.Add(1)
			default:
				t.Errorf("unexpected purchase error: %v", pErr)
			}
		}(i)
	}
	wg.Wait()
	if okCnt.Load() != 3 || oosCnt.Load() != 9 {
		t.Fatalf("limited stock race invariant violated: ok=%d outOfStock=%d", okCnt.Load(), oosCnt.Load())
	}
	finalSKU, _, _ := st.GetMallSKU(ctx, sku.SKUID)
	if finalSKU.StockSold != 3 {
		t.Fatalf("expected stockSold=3, got %d", finalSKU.StockSold)
	}
	// Verify ExtraSplit legs passed to ChargeBuyer sum to netCents (300 creator + 700 platform = 1000).
	foundSplit := false
	for _, ch := range settle.charges {
		if ch.WorkID == sku.SKUID && len(ch.ExtraSplit) == 2 &&
			ch.ExtraSplit[0].RecipientAccountID == "creator-collab" && ch.ExtraSplit[0].AmountCents == 300 &&
			ch.ExtraSplit[1].RecipientAccountID == api.SettlementRecipientPlatform && ch.ExtraSplit[1].AmountCents == 700 {
			foundSplit = true
			break
		}
	}
	if !foundSplit {
		t.Fatalf("expected co-brand ExtraSplit (300 creator + 700 platform) in settlement charges: %+v", settle.charges)
	}

	// Transient decoration grant failure -> grant_pending + enqueues "storefront.retry-decoration-grant" on QueueHeavy!
	unlimitedSKU, _ := st.CreateMallSKU(ctx, api.CreateMallSKUInput{
		SKUID: "sku-retry-test", Title: "Retry Frame", BundleType: api.BundleTypeAvatarFrame,
		DecorationItemIDs: []string{"frame-star"}, PriceCents: 500, Currency: "CNY", StockLimit: 0, Active: true, Now: now,
	})
	decos.failGrant = errors.New("decorations service transient outage")
	pendingOut, err := st.PurchaseMallSKU(ctx, api.PurchaseMallSKUInput{
		BuyerAccountID: "buyer-retry", SKUID: unlimitedSKU.SKUID, IdempotencyKey: "retry-1", Now: now,
	})
	if err != nil {
		t.Fatalf("expected paid order in grant_pending despite transient grant outage, got err=%v", err)
	}
	if pendingOut.Order.Status != api.MallOrderStatusGrantPending {
		t.Fatalf("expected status grant_pending, got %s", pendingOut.Order.Status)
	}
	if len(jobQueue.reqs) != 1 || jobQueue.reqs[0].Queue != jobs.QueueHeavy || jobQueue.reqs[0].Kind != api.JobKindRetryDecorationGrant {
		t.Fatalf("expected heavy retry job enqueued, got %+v", jobQueue.reqs)
	}
	var payload struct {
		OrderID string `json:"orderId"`
	}
	_ = json.Unmarshal(jobQueue.reqs[0].Payload, &payload)
	if payload.OrderID != pendingOut.Order.OrderID {
		t.Fatalf("retry job orderId mismatch: %q vs %q", payload.OrderID, pendingOut.Order.OrderID)
	}

	// Restore decorations service & run RetryMallOrderGrant -> transitions to granted!
	decos.failGrant = nil
	retried, err := st.RetryMallOrderGrant(ctx, pendingOut.Order.OrderID, now+5000)
	if err != nil || retried.Status != api.MallOrderStatusGranted || len(retried.GrantResults) != 1 {
		t.Fatalf("RetryMallOrderGrant failed: %+v err=%v", retried, err)
	}
}

// --- Test 4: Showcase Atomic Stock Reservation, Expiry Sweep, Fulfillment & Digital Download ---

func TestMongoStoreShowcaseReservationConcurrencyExpiryFulfillmentAndDigitalDownload(t *testing.T) {
	initial := map[string]int64{
		"buyer-phys":    10000,
		"buyer-digital": 10000,
	}
	settle := newFakeSettlement(initial)
	objs := &fakeObjectStore{}
	ctx, conn, st := newTestStore(t, store.Dependencies{
		Settlement: settle,
		Objects:    objs,
	})
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC).UnixMilli()

	// Create physical merch with totalStock = 5.
	merch, err := st.CreateShowcaseProduct(ctx, api.CreateShowcaseProductInput{
		CreatorAccountID: "creator-shop",
		CreatorUID:       2001,
		Kind:             api.ShowcaseKindPhysicalMerch,
		Title:            "Acrylic Standee",
		Description:      "Limited merch",
		ImageKeys:        []string{"merch-image/c2001/standee.png"},
		PriceCents:       1500,
		Currency:         "CNY",
		TotalStock:       5,
		Active:           true,
		Now:              now,
	})
	if err != nil {
		t.Fatalf("CreateShowcaseProduct(merch): %v", err)
	}

	// Fire 10 concurrent reservations of qty=2 against totalStock=5 -> strictly 2 succeed (reserved=4), 8 out_of_stock!
	var resOK, resOOS atomic.Int64
	var reservedOrderIDs []string
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ord, oErr := st.CreateShowcaseOrder(ctx, api.CreateShowcaseOrderInput{
				BuyerAccountID:  fmt.Sprintf("shopper-%d", idx),
				ProductID:       merch.ProductID,
				Quantity:        2,
				ShippingAddress: "123 Anime Street",
				Now:             now,
			})
			switch {
			case oErr == nil:
				resOK.Add(1)
				mu.Lock()
				reservedOrderIDs = append(reservedOrderIDs, ord.OrderID)
				mu.Unlock()
			case errors.Is(oErr, api.ErrOutOfStock):
				resOOS.Add(1)
			default:
				t.Errorf("unexpected reserve err: %v", oErr)
			}
		}(i)
	}
	wg.Wait()
	if resOK.Load() != 2 || resOOS.Load() != 8 {
		t.Fatalf("reservation concurrency invariant violated: ok=%d oos=%d", resOK.Load(), resOOS.Load())
	}
	afterRes, _, _ := st.GetShowcaseProduct(ctx, merch.ProductID)
	if afterRes.ReservedStock != 4 || afterRes.AvailableStock() != 1 {
		t.Fatalf("expected reservedStock=4 available=1, got %+v", afterRes)
	}

	// Deleting product while reservedStock > 0 must be blocked!
	if _, _, err := st.DeleteShowcaseProduct(ctx, "creator-shop", merch.ProductID, now); !errors.Is(err, api.ErrProductHasActiveOrders) {
		t.Fatalf("expected ErrProductHasActiveOrders, got %v", err)
	}

	// Sweep expired reservations after 31 minutes -> both unpaid orders expire and return reservedStock -> 0!
	expiredCnt, err := st.SweepExpiredShowcaseReservations(ctx, now+31*60*1000)
	if err != nil || expiredCnt != 2 {
		t.Fatalf("expected 2 expired orders, got count=%d err=%v", expiredCnt, err)
	}
	afterSweep, _, _ := st.GetShowcaseProduct(ctx, merch.ProductID)
	if afterSweep.ReservedStock != 0 || afterSweep.AvailableStock() != 5 {
		t.Fatalf("expected all reservedStock returned (0 reserved, 5 available), got %+v", afterSweep)
	}

	// End-to-end physical merch lifecycle: reserve -> pay -> preparing -> shipped -> delivered -> confirm-receipt!
	physOrd, err := st.CreateShowcaseOrder(ctx, api.CreateShowcaseOrderInput{
		BuyerAccountID: "buyer-phys", ProductID: merch.ProductID, Quantity: 2, ShippingAddress: "456 Akiba Ave", Now: now + 32*60*1000,
	})
	if err != nil {
		t.Fatalf("CreateShowcaseOrder(phys): %v", err)
	}
	paidOrd, err := st.PayShowcaseOrder(ctx, "buyer-phys", physOrd.OrderID, now+33*60*1000)
	if err != nil || paidOrd.Status != api.ShowcaseOrderStatusPaid {
		t.Fatalf("PayShowcaseOrder(phys) failed: %+v err=%v", paidOrd, err)
	}
	afterPay, _, _ := st.GetShowcaseProduct(ctx, merch.ProductID)
	if afterPay.ReservedStock != 0 || afterPay.SoldStock != 2 || afterPay.AvailableStock() != 3 {
		t.Fatalf("expected reserved=0 sold=2 avail=3, got %+v", afterPay)
	}
	// Reject shipped without carrier/tracking.
	if _, err := st.UpdateShowcaseFulfillment(ctx, api.UpdateFulfillmentInput{
		OrderID: physOrd.OrderID, CreatorAccountID: "creator-shop", Status: api.ShowcaseOrderStatusShipped, Now: now + 34*60*1000,
	}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput without tracking info, got %v", err)
	}
	if _, err := st.UpdateShowcaseFulfillment(ctx, api.UpdateFulfillmentInput{
		OrderID: physOrd.OrderID, CreatorAccountID: "creator-shop", Status: api.ShowcaseOrderStatusPreparing, Now: now + 34*60*1000,
	}); err != nil {
		t.Fatalf("preparing transition failed: %v", err)
	}
	shipped, err := st.UpdateShowcaseFulfillment(ctx, api.UpdateFulfillmentInput{
		OrderID: physOrd.OrderID, CreatorAccountID: "creator-shop", Status: api.ShowcaseOrderStatusShipped, TrackingCarrier: "SF-Express", TrackingNumber: "SF123456", Now: now + 35*60*1000,
	})
	if err != nil || shipped.Status != api.ShowcaseOrderStatusShipped || shipped.TrackingNumber != "SF123456" {
		t.Fatalf("shipped transition failed: %+v err=%v", shipped, err)
	}
	if _, err := st.UpdateShowcaseFulfillment(ctx, api.UpdateFulfillmentInput{
		OrderID: physOrd.OrderID, CreatorAccountID: "creator-shop", Status: api.ShowcaseOrderStatusDelivered, Now: now + 36*60*1000,
	}); err != nil {
		t.Fatalf("delivered transition failed: %v", err)
	}
	completed, err := st.ConfirmShowcaseOrderReceipt(ctx, "buyer-phys", physOrd.OrderID, now+37*60*1000)
	if err != nil || completed.Status != api.ShowcaseOrderStatusCompleted {
		t.Fatalf("confirm receipt failed: %+v err=%v", completed, err)
	}

	// Digital good lifecycle: pay -> auto-transitions directly to delivered -> presigned download!
	digProd, err := st.CreateShowcaseProduct(ctx, api.CreateShowcaseProductInput{
		CreatorAccountID: "creator-shop", CreatorUID: 2001, Kind: api.ShowcaseKindDigitalGood,
		Title: "Artbook PDF Pack", DigitalAssetKey: "commerce-asset/c2001/artbook.zip", PriceCents: 900, Currency: "CNY", TotalStock: 50, Active: true, Now: now,
	})
	if err != nil {
		t.Fatalf("CreateShowcaseProduct(digital): %v", err)
	}
	digOrd, err := st.CreateShowcaseOrder(ctx, api.CreateShowcaseOrderInput{
		BuyerAccountID: "buyer-digital", ProductID: digProd.ProductID, Quantity: 1, Now: now,
	})
	if err != nil {
		t.Fatalf("CreateShowcaseOrder(digital): %v", err)
	}
	digPaid, err := st.PayShowcaseOrder(ctx, "buyer-digital", digOrd.OrderID, now+1000)
	if err != nil || digPaid.Status != api.ShowcaseOrderStatusDelivered {
		t.Fatalf("expected digital_good auto-delivered on pay, got %+v err=%v", digPaid, err)
	}
	dl, err := st.PresignShowcaseDigitalDownload(ctx, "buyer-digital", digOrd.OrderID, now+2000)
	if err != nil || dl.AssetKey != "commerce-asset/c2001/artbook.zip" || dl.URL == "" {
		t.Fatalf("PresignShowcaseDigitalDownload failed: %+v err=%v", dl, err)
	}

	// Verify AssetReader, CollectAnalyticsCounters, ExportAccountData, CleanupAccountData & Index Inspection.
	var assetCount int
	if err := (store.AssetReader{Store: conn}).AssetUses(ctx, 16, func(p media.Page) error {
		assetCount += len(p.Uses)
		return nil
	}); err != nil || assetCount < 2 {
		t.Fatalf("expected >= 2 asset uses scanned, got %d err=%v", assetCount, err)
	}

	counters, err := st.CollectAnalyticsCounters(ctx, "2026-12-08")
	if err != nil || counters["storefront_showcase_orders_day"] < 4 {
		t.Fatalf("unexpected analytics counters: %+v err=%v", counters, err)
	}

	exp, err := st.ExportAccountData(ctx, "buyer-phys")
	if err != nil || len(exp.BuyerOrders) != 1 {
		t.Fatalf("ExportAccountData failed: %+v err=%v", exp, err)
	}
	if err := st.CleanupAccountData(ctx, "buyer-phys"); err != nil {
		t.Fatalf("CleanupAccountData failed: %v", err)
	}
	expAfter, _ := st.ExportAccountData(ctx, "buyer-phys")
	if expAfter.BuyerOrders[0].ShippingAddress != "" {
		t.Fatalf("expected buyer shippingAddress PII scrubbed after cleanup, got %q", expAfter.BuyerOrders[0].ShippingAddress)
	}

	// Verify read-only maintenance index inspection returns valid observations with zero missing indexes!
	insp := storemaint.Inspection(conn)
	if !insp.Valid() {
		t.Fatalf("invalid maintenance inspection metadata: %+v", insp)
	}
	findings, err := insp.Inspect(ctx)
	if err != nil || len(findings) == 0 {
		t.Fatalf("expected non-empty index inspection findings on ensured DB, got %+v err=%v", findings, err)
	}
	for _, f := range findings {
		if !f.Valid() {
			t.Errorf("invalid inspection finding: %+v", f)
		}
		if f.Class == "index.missing" {
			t.Errorf("unexpected missing index in %s: %+v", f.ID, f)
		}
		if f.Class == "data.scalar-duplicate-groups" && f.Count > 0 {
			t.Errorf("unexpected duplicate groups in %s: %d", f.ID, f.Count)
		}
	}
}

func TestDatastoreOutboxEventsAndAtomicRollback(t *testing.T) {
	events := &captureEvents{}
	settle := newFakeSettlement(map[string]int64{
		"ev-vip":      20000,
		"ev-vip-fail": 20000,
		"ev-merch":    20000,
	})
	ctx, _, st := newTestStore(t, store.Dependencies{
		Events:     events,
		Settlement: settle,
		Coins:      newFakeCoins(),
	})
	dec1 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).UnixMilli()

	// Create VIP plan & physical merch product.
	if _, err := st.CreateVIPPlan(ctx, api.CreateVIPPlanInput{
		PlanID: "vip-ev", Name: "VIP Event Plan", BillingMonths: 1, PriceCents: 2000, Currency: "CNY",
		MonthlyCoins: 5, MonthlyCouponCents: 500, Active: true, Now: dec1,
	}); err != nil {
		t.Fatal(err)
	}
	prod, err := st.CreateShowcaseProduct(ctx, api.CreateShowcaseProductInput{
		CreatorAccountID: "ev-creator", CreatorUID: 9001, Kind: api.ShowcaseKindPhysicalMerch,
		Title: "Event Hoodie", PriceCents: 3000, Currency: "CNY", TotalStock: 5, Active: true, Now: dec1,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. SubscribeVIP emits commerce.vip.granted inside WithinTx.
	if _, err := st.SubscribeVIP(ctx, api.SubscribeVIPInput{
		AccountID: "ev-vip", PlanID: "vip-ev", AutoRenew: true, IdempotencyKey: "ev-vip-1", Now: dec1,
	}); err != nil {
		t.Fatal(err)
	}
	vipN, vipInTx := events.count("commerce.vip.granted")
	if vipN != 1 || !vipInTx {
		t.Fatalf("expected 1 in-tx commerce.vip.granted on subscribe, got count=%d inTx=%v", vipN, vipInTx)
	}

	// 2. SweepVIPSubscriptions renewal emits commerce.vip.granted inside WithinTx.
	jan2 := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC).UnixMilli()
	sweepRes, err := st.SweepVIPSubscriptions(ctx, jan2)
	if err != nil || sweepRes.RenewedCount != 1 {
		t.Fatalf("expected 1 renewal, got %+v err=%v", sweepRes, err)
	}
	vipN, vipInTx = events.count("commerce.vip.granted")
	if vipN != 2 || !vipInTx {
		t.Fatalf("expected 2 in-tx commerce.vip.granted after renewal, got count=%d inTx=%v", vipN, vipInTx)
	}

	// 3. PayShowcaseOrder emits commerce.merch.ordered inside WithinTx.
	ord, err := st.CreateShowcaseOrder(ctx, api.CreateShowcaseOrderInput{
		BuyerAccountID: "ev-merch", ProductID: prod.ProductID, Quantity: 2, ShippingAddress: "77 Outbox St", Now: dec1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PayShowcaseOrder(ctx, "ev-merch", ord.OrderID, dec1+1000); err != nil {
		t.Fatal(err)
	}
	merchN, merchInTx := events.count("commerce.merch.ordered")
	if merchN != 1 || !merchInTx {
		t.Fatalf("expected 1 in-tx commerce.merch.ordered on PayShowcaseOrder, got count=%d inTx=%v", merchN, merchInTx)
	}

	// Verify all event payloads are valid JSON.
	for _, it := range events.items {
		var m map[string]any
		if err := json.Unmarshal(it.Event.Payload, &m); err != nil {
			t.Fatalf("invalid JSON payload for topic %s: %v", it.Event.Topic, err)
		}
	}

	// 4. Outbox failure rolls back VIP subscription write atomically.
	boom := errors.New("outbox write failed")
	events.mu.Lock()
	events.failOn = "commerce.vip.granted"
	events.failErr = boom
	events.mu.Unlock()
	if _, err := st.SubscribeVIP(ctx, api.SubscribeVIPInput{
		AccountID: "ev-vip-fail", PlanID: "vip-ev", AutoRenew: false, IdempotencyKey: "ev-vip-rb", Now: dec1,
	}); !errors.Is(err, boom) {
		t.Fatalf("expected outbox error on SubscribeVIP, got %v", err)
	}
	if _, found, err := st.GetVIPSubscription(ctx, "ev-vip-fail"); err != nil || found {
		t.Fatalf("expected rolled back VIP subscription (found=false), got found=%v err=%v", found, err)
	}

	// 5. Outbox failure rolls back PayShowcaseOrder order status and stock deduction atomically.
	ord2, err := st.CreateShowcaseOrder(ctx, api.CreateShowcaseOrderInput{
		BuyerAccountID: "ev-merch", ProductID: prod.ProductID, Quantity: 1, ShippingAddress: "77 Outbox St", Now: dec1 + 2000,
	})
	if err != nil {
		t.Fatal(err)
	}
	events.mu.Lock()
	events.failOn = "commerce.merch.ordered"
	events.failErr = boom
	events.mu.Unlock()
	if _, err := st.PayShowcaseOrder(ctx, "ev-merch", ord2.OrderID, dec1+3000); !errors.Is(err, boom) {
		t.Fatalf("expected outbox error on PayShowcaseOrder, got %v", err)
	}
	afterRB, _, err := st.GetShowcaseProduct(ctx, prod.ProductID)
	if err != nil || afterRB.SoldStock != 2 || afterRB.ReservedStock != 1 {
		t.Fatalf("expected stock deduction rolled back (sold=2, reserved=1), got %+v err=%v", afterRB, err)
	}
}

func TestPurchaseMallSKUPersistsPendingOrderBeforeChargeAndRecoversCrashWindow(t *testing.T) {
	settle := newFakeSettlement(map[string]int64{
		"buyer-crash": 3000,
	})
	decos := &fakeDecorations{
		catalog: map[string]api.DecorationCatalogSummary{
			"frame-gold": {ItemID: "frame-gold", Slot: "avatar_frame", Name: "Gold Frame", Active: true},
		},
	}
	ctx, conn, st := newTestStore(t, store.Dependencies{
		Settlement:  settle,
		Decorations: decos,
	})
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC).UnixMilli()

	sku, err := st.CreateMallSKU(ctx, api.CreateMallSKUInput{
		SKUID:             "sku-crash-safe",
		Title:             "Crash Safe Gold Frame",
		BundleType:        api.BundleTypeAvatarFrame,
		DecorationItemIDs: []string{"frame-gold"},
		PriceCents:        1000,
		Currency:          "CNY",
		StockLimit:        2,
		Active:            true,
		Now:               now,
	})
	if err != nil {
		t.Fatalf("CreateMallSKU: %v", err)
	}

	// 1. Verify a durable "pending" mall_orders document is already persisted BEFORE ChargeBuyer executes!
	var sawPendingBeforeCharge bool
	settle.onCharge = func(in api.ChargeBuyerInput) {
		var pendingDoc struct {
			OrderID string `store:"orderId"`
			Status  string `store:"status"`
		}
		if findErr := conn.Collection("storefront-mall-orders").FindOne(
			ctx,
			datastore.Eq("orderId", in.OrderID),
			datastore.FindOneOptions{},
			&pendingDoc,
		); findErr == nil && pendingDoc.Status == api.MallOrderStatusPending {
			sawPendingBeforeCharge = true
		}
	}

	// First attempt fails at ChargeBuyer -> stock rolls back to 0, failed pre-settlement doc does not block retry or appear in buyer order history.
	settle.failNext = errors.New("insufficient wallet balance")
	if _, err := st.PurchaseMallSKU(ctx, api.PurchaseMallSKUInput{
		BuyerAccountID: "buyer-crash",
		SKUID:          sku.SKUID,
		IdempotencyKey: "idem-crash-1",
		Now:            now,
	}); !errors.Is(err, api.ErrInsufficientFunds) {
		t.Fatalf("expected ErrInsufficientFunds, got %v", err)
	}
	if !sawPendingBeforeCharge {
		t.Fatal("expected durable pending storefront-mall-orders record BEFORE ChargeBuyer ran")
	}
	afterFailSKU, _, _ := st.GetMallSKU(ctx, sku.SKUID)
	if afterFailSKU.StockSold != 0 {
		t.Fatalf("expected stockSold=0 after failed ChargeBuyer, got %d", afterFailSKU.StockSold)
	}
	visibleOrders, visibleTotal, err := st.ListMallOrders(ctx, "buyer-crash", 1, 20)
	if err != nil || visibleTotal != 0 || len(visibleOrders) != 0 {
		t.Fatalf("expected failed pre-settlement record hidden from ListMallOrders, got total=%d orders=%+v err=%v", visibleTotal, visibleOrders, err)
	}

	// Retry with the same IdempotencyKey after wallet recovery succeeds cleanly!
	settle.onCharge = nil
	okOut, err := st.PurchaseMallSKU(ctx, api.PurchaseMallSKUInput{
		BuyerAccountID: "buyer-crash",
		SKUID:          sku.SKUID,
		IdempotencyKey: "idem-crash-1",
		Now:            now + 1000,
	})
	if err != nil || okOut.Order.Status != api.MallOrderStatusGranted {
		t.Fatalf("expected retry after failed charge to succeed, got %+v err=%v", okOut, err)
	}

	// 2. Simulate crash right AFTER ChargeBuyer deducted buyer money and persisted pending order + stockSold=2,
	// BEFORE storefront finalized status -> idempotent replay MUST finalize without double-charging or double stock deduction!
	if _, err := conn.Collection("storefront-mall-skus").UpdateOne(
		ctx,
		datastore.Eq("skuId", sku.SKUID),
		datastore.NewMutation().Inc("stockSold", int64(1)),
		false,
	); err != nil {
		t.Fatal(err)
	}
	crashedOrderID := "ord-crashed-mid-flight"
	_, err = settle.ChargeBuyer(ctx, api.ChargeBuyerInput{
		OrderID:            crashedOrderID,
		BuyerAccountID:     "buyer-crash",
		RecipientAccountID: api.SettlementRecipientPlatform,
		WorkKind:           "mall_sku",
		WorkID:             sku.SKUID,
		Category:           api.SettlementCategoryMall,
		AmountCents:        1000,
		Currency:           "CNY",
		IdempotencyKey:     "mall:buy:buyer-crash:idem-crash-2",
		Now:                now + 2000,
	})
	if err != nil {
		t.Fatalf("seed settled charge before simulated crash: %v", err)
	}
	if err := conn.Collection("storefront-mall-orders").InsertOne(ctx, map[string]any{
		"_id":               crashedOrderID,
		"orderId":           crashedOrderID,
		"buyerAccountId":    "buyer-crash",
		"skuId":             sku.SKUID,
		"skuTitle":          sku.Title,
		"decorationItemIds": []string{"frame-gold"},
		"amountCents":       int64(1000),
		"currency":          "CNY",
		"status":            api.MallOrderStatusPending,
		"idempotencyKey":    "idem-crash-2",
		"createdAt":         now + 2000,
		"updatedAt":         now + 2000,
	}); err != nil {
		t.Fatalf("seed pending mall order: %v", err)
	}

	recovered, err := st.PurchaseMallSKU(ctx, api.PurchaseMallSKUInput{
		BuyerAccountID: "buyer-crash",
		SKUID:          sku.SKUID,
		IdempotencyKey: "idem-crash-2",
		Now:            now + 3000,
	})
	if err != nil {
		t.Fatalf("expected crash-window pending order recovery to succeed, got %v", err)
	}
	if !recovered.Idempotent || recovered.Order.OrderID != crashedOrderID || recovered.Order.Status != api.MallOrderStatusGranted || recovered.Order.SettlementTxID == "" {
		t.Fatalf("unexpected recovered order: %+v", recovered)
	}
	finalSKU, _, _ := st.GetMallSKU(ctx, sku.SKUID)
	if finalSKU.StockSold != 2 {
		t.Fatalf("expected stockSold=2 without double reservation, got %d", finalSKU.StockSold)
	}
	balAfter, _ := settle.GetWalletBalance(ctx, "buyer-crash", "CNY")
	if balAfter != 1000 {
		t.Fatalf("expected buyer charged exactly twice (3000 - 2*1000 = 1000), got %d", balAfter)
	}
}
