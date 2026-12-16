package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/checkout"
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

type stubRuntimeCfg struct{ raw []byte }

func (r stubRuntimeCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	return r.raw, 1, len(r.raw) > 0, nil
}

type stubTrustReader struct {
	factors map[string]float64
}

func (r stubTrustReader) EvaluateWorkTrust(_ context.Context, targetKind, targetID, creatorAccountID string, _, _ int64) (WorkTrustSignal, error) {
	f, ok := r.factors[targetKind+":"+targetID]
	if !ok {
		f = 1.0
	}
	return WorkTrustSignal{
		TargetKind:       targetKind,
		TargetID:         targetID,
		CreatorAccountID: creatorAccountID,
		FraudFactor:      f,
	}, nil
}

type stubVideoAccess struct {
	videos map[string]VideoAccessInfo
}

func (v stubVideoAccess) ResolveAccess(_ context.Context, ref string) (VideoAccessInfo, bool, error) {
	info, ok := v.videos[ref]
	return info, ok, nil
}

func (v stubVideoAccess) VerifyUnlockToken(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}

type captureNotifications struct {
	mu     sync.Mutex
	events []NoticeEvent
}

func (n *captureNotifications) Notify(_ context.Context, ev NoticeEvent) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, ev)
	return nil
}

func (n *captureNotifications) EnqueueFanout(_ context.Context, _ FanoutEvent) error { return nil }

func newTestStore(t *testing.T, deps Dependencies) (context.Context, datastore.Store, *MonetizationStore) {
	t.Helper()
	ds := datastoretest.NewStore(t, "domains.monetization", Schema())
	st := New(ds, deps)
	return t.Context(), ds, st
}

func TestMongoSettlementConcurrentOverdraftAndIdempotency(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC).UnixMilli()

	// Admin credit 1000 cents; replay with same key must be idempotent, mismatched amount conflicts.
	c1, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{
		TargetAccountID: "buyer-race",
		AmountCents:     1000,
		Currency:        "CNY",
		IdempotencyKey:  "topup-1000",
		AdminAccountID:  "admin-1",
		Now:             now,
	})
	if err != nil || c1.BalanceAfter != 1000 || c1.Idempotent {
		t.Fatalf("unexpected c1: %+v err=%v", c1, err)
	}
	c2, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{
		TargetAccountID: "buyer-race",
		AmountCents:     1000,
		Currency:        "CNY",
		IdempotencyKey:  "topup-1000",
		AdminAccountID:  "admin-1",
		Now:             now + 1000,
	})
	if err != nil || !c2.Idempotent || c2.BalanceAfter != 1000 || c2.TxID != c1.TxID {
		t.Fatalf("expected idempotent topup replay, got %+v err=%v", c2, err)
	}
	if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{
		TargetAccountID: "buyer-race",
		AmountCents:     2000,
		Currency:        "CNY",
		IdempotencyKey:  "topup-1000",
		AdminAccountID:  "admin-1",
		Now:             now + 2000,
	}); !errors.Is(err, api.ErrIdempotencyConflict) {
		t.Fatalf("expected ErrIdempotencyConflict, got %v", err)
	}

	// Fire 8 concurrent debits of 400 cents against balance=1000 -> strictly 2 succeed (800 spent), 6 rejected!
	var okCount, insuffCount atomic.Int64
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, debErr := st.ChargeBuyer(ctx, api.ChargeBuyerInput{
				BuyerAccountID:     "buyer-race",
				RecipientAccountID: "creator-race",
				Category:           "storefront_order",
				AmountCents:        400,
				Currency:           "CNY",
				CommissionBps:      1500,
				IdempotencyKey:     fmt.Sprintf("race-charge-%d", idx),
				Now:                now + 3000 + int64(idx),
			})
			switch {
			case debErr == nil:
				okCount.Add(1)
			case errors.Is(debErr, api.ErrInsufficientFunds):
				insuffCount.Add(1)
			default:
				t.Errorf("unexpected concurrent debit error: %v", debErr)
			}
		}(i)
	}
	wg.Wait()

	if okCount.Load() != 2 || insuffCount.Load() != 6 {
		t.Fatalf("overdraft invariant broken: ok=%d insufficient=%d", okCount.Load(), insuffCount.Load())
	}
	bal, err := st.GetWalletBalance(ctx, "buyer-race", "CNY")
	if err != nil || bal != 200 {
		t.Fatalf("expected final buyer balance=200, got %d err=%v", bal, err)
	}
	creatorWallet, _, _, err := st.GetWalletAndLedger(ctx, api.WalletLedgerQuery{AccountID: "creator-race", Currency: "CNY"})
	if err != nil || creatorWallet.EarningsAvailableCents != 680 { // 2 * (400 - 60)
		t.Fatalf("expected creator earnings=680, got %+v err=%v", creatorWallet, err)
	}
}

func TestMongoEscrowFreezePartialReleaseAndRefund(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	now := time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC).UnixMilli()

	if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{
		TargetAccountID: "payer-esc", AmountCents: 2000, Currency: "CNY", IdempotencyKey: "esc-topup", Now: now,
	}); err != nil {
		t.Fatal(err)
	}

	frz, err := st.FreezeEscrow(ctx, api.EscrowFreezeInput{
		EscrowID: "esc-1", PayerAccountID: "payer-esc", Category: "commission", RefID: "comm-1",
		AmountCents: 1000, Currency: "CNY", IdempotencyKey: "frz-1", Now: now + 1000,
	})
	if err != nil || frz.Status != api.EscrowStatusHeld || frz.BuyerBalanceAfter != 1000 || frz.Idempotent {
		t.Fatalf("FreezeEscrow failed: %+v err=%v", frz, err)
	}
	// Idempotent freeze replay.
	frzReplay, err := st.FreezeEscrow(ctx, api.EscrowFreezeInput{
		EscrowID: "esc-1", PayerAccountID: "payer-esc", Category: "commission", RefID: "comm-1",
		AmountCents: 1000, Currency: "CNY", IdempotencyKey: "frz-1", Now: now + 1500,
	})
	if err != nil || !frzReplay.Idempotent || frzReplay.TxID != frz.TxID {
		t.Fatalf("FreezeEscrow replay mismatch: %+v err=%v", frzReplay, err)
	}

	// Partial milestone release 400 cents @ 10% fee -> 40 fee + 360 net.
	rel1, err := st.ReleaseEscrow(ctx, api.EscrowReleaseInput{
		EscrowID: "esc-1", RecipientAccountID: "artist-1", CommissionBps: 1000,
		AmountCents: 400, IdempotencyKey: "rel-m1", Now: now + 2000,
	})
	if err != nil || rel1.Status != api.EscrowStatusPartiallyReleased || rel1.PlatformFeeCents != 40 || rel1.NetCents != 360 || rel1.Idempotent {
		t.Fatalf("partial ReleaseEscrow failed: %+v err=%v", rel1, err)
	}
	rel1Replay, err := st.ReleaseEscrow(ctx, api.EscrowReleaseInput{
		EscrowID: "esc-1", RecipientAccountID: "artist-1", CommissionBps: 1000,
		AmountCents: 400, IdempotencyKey: "rel-m1", Now: now + 2100,
	})
	if err != nil || !rel1Replay.Idempotent || rel1Replay.TxID != rel1.TxID {
		t.Fatalf("partial release replay mismatch: %+v err=%v", rel1Replay, err)
	}

	for _, in := range []api.EscrowReleaseInput{
		{EscrowID: "esc-1", RecipientAccountID: "artist-1", CommissionBps: 1000, AmountCents: 401, IdempotencyKey: "rel-m1"},
		{EscrowID: "esc-1", RecipientAccountID: "artist-2", CommissionBps: 1000, AmountCents: 400, IdempotencyKey: "rel-m1"},
	} {
		if _, err := st.ReleaseEscrow(ctx, in); !errors.Is(err, api.ErrIdempotencyConflict) {
			t.Errorf("changed release accepted: %v", err)
		}
	}

	// Over-release rejected.
	if _, err := st.ReleaseEscrow(ctx, api.EscrowReleaseInput{
		EscrowID: "esc-1", RecipientAccountID: "artist-1", CommissionBps: 1000,
		AmountCents: 700, IdempotencyKey: "rel-over", Now: now + 2200,
	}); !errors.Is(err, api.ErrInvalidEscrowState) {
		t.Fatalf("expected ErrInvalidEscrowState on over-release, got %v", err)
	}

	// Refund remaining 600 cents back to payer wallet.
	ref, err := st.RefundEscrow(ctx, api.EscrowRefundInput{
		EscrowID: "esc-1", AmountCents: 0, IdempotencyKey: "ref-rem", Now: now + 3000,
	})
	if err != nil || ref.Status != api.EscrowStatusRefunded || ref.GrossCents != 600 || ref.BuyerBalanceAfter != 1600 {
		t.Fatalf("RefundEscrow failed: %+v err=%v", ref, err)
	}
	if _, err := st.RefundEscrow(ctx, api.EscrowRefundInput{EscrowID: "esc-1", AmountCents: 12, IdempotencyKey: "ref-rem"}); !errors.Is(err, api.ErrIdempotencyConflict) {
		t.Errorf("changed refund accepted: %v", err)
	}
	payerWallet, _, _, err := st.GetWalletAndLedger(ctx, api.WalletLedgerQuery{AccountID: "payer-esc", Currency: "CNY"})
	if err != nil || payerWallet.BalanceCents != 1600 || payerWallet.FrozenCents != 0 {
		t.Fatalf("unexpected payer wallet after escrow close: %+v err=%v", payerWallet, err)
	}
	artistWallet, _, _, err := st.GetWalletAndLedger(ctx, api.WalletLedgerQuery{AccountID: "artist-1", Currency: "CNY"})
	if err != nil || artistWallet.EarningsAvailableCents != 360 {
		t.Fatalf("unexpected artist wallet: %+v err=%v", artistWallet, err)
	}
}

func TestMongoChargingCallbackAndThankYouLeaderboards(t *testing.T) {
	notifs := &captureNotifications{}
	ctx, _, st := newTestStore(t, Dependencies{Notifications: notifs})
	adapter := &checkout.Adapter{}
	decNow := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC).UnixMilli()
	novNow := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC).UnixMilli()

	// Fund supporters.
	for _, acct := range []string{"sup-1", "sup-2"} {
		if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{
			TargetAccountID: acct, AmountCents: 10000, Currency: "CNY", IdempotencyKey: "seed-" + acct, Now: novNow,
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Reject self-tip and out-of-range tip.
	if _, err := st.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID: "creator-1", RecipientAccountID: "creator-1", AmountCents: 500, IdempotencyKey: "self-tip", Now: decNow,
	}, adapter); !errors.Is(err, api.ErrCannotTipSelf) {
		t.Fatalf("expected ErrCannotTipSelf, got %v", err)
	}
	if _, err := st.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID: "sup-1", RecipientAccountID: "creator-1", AmountCents: 50, IdempotencyKey: "too-small", Now: decNow,
	}, adapter); !errors.Is(err, api.ErrChargeOutOfRange) {
		t.Fatalf("expected ErrChargeOutOfRange, got %v", err)
	}

	// Supporter 1 tips in November (1500) + December (1000) on video "vid-A".
	if _, err := st.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID: "sup-1", BuyerUID: 101, RecipientAccountID: "creator-1", RecipientUID: 201,
		WorkKind: "video", WorkID: "vid-A", AmountCents: 1500, Message: "Nov tip", IdempotencyKey: "tip-nov-1", Now: novNow,
	}, adapter); err != nil {
		t.Fatal(err)
	}
	chDec, err := st.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID: "sup-1", BuyerUID: 101, RecipientAccountID: "creator-1", RecipientUID: 201,
		WorkKind: "video", WorkID: "vid-A", AmountCents: 1000, Message: "Dec tip", IdempotencyKey: "tip-dec-1", Now: decNow,
	}, adapter)
	if err != nil || chDec.Charge.Status != api.OrderStatusSettled || chDec.Charge.PlatformFeeCents != 150 || chDec.Charge.NetCents != 850 {
		t.Fatalf("wallet charge failed: %+v err=%v", chDec, err)
	}

	// Supporter 2 tips anonymously via callback mode (2000 cents) -> pending, not yet on board!
	cbOut, err := st.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID: "sup-2", BuyerUID: 102, RecipientAccountID: "creator-1", RecipientUID: 201,
		WorkKind: "video", WorkID: "vid-A", AmountCents: 2000, PayMode: api.PayModeCallback,
		Anonymous: true, Message: "Secret fan", IdempotencyKey: "tip-cb-1", Now: decNow + 1000,
	}, adapter)
	if err != nil || cbOut.Charge.Status != api.OrderStatusPending || cbOut.PaymentIntent == nil {
		t.Fatalf("callback charge creation failed: %+v err=%v", cbOut, err)
	}

	// Board before callback settlement only shows sup-1.
	beforeBoard, err := st.GetThankYouBoard(ctx, api.ThankYouQuery{
		Scope: api.ThankYouScopeCreator, CreatorAccountID: "creator-1", Period: api.ThankYouPeriodMonthly, MonthKey: "2026-12",
	})
	if err != nil || len(beforeBoard) != 1 || beforeBoard[0].TotalCents != 1000 {
		t.Fatalf("unexpected pre-callback board: %+v err=%v", beforeBoard, err)
	}

	// Amount mismatch callback rejected!
	if _, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: cbOut.Charge.OrderID, EventID: "evt-bad", Status: "paid", AmountCents: 1999, Currency: "CNY",
	}, decNow+2000); !errors.Is(err, api.ErrAmountMismatch) {
		t.Fatalf("expected ErrAmountMismatch, got %v", err)
	}

	// Valid callback settles order and updates boards; replay is strictly idempotent.
	cbSettle, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: cbOut.Charge.OrderID, Provider: "internal_prepaid", ProviderTxID: "gw-1",
		EventID: "evt-ok-1", Status: "paid", AmountCents: 2000, Currency: "CNY", SettledAtMillis: decNow + 3000,
	}, decNow+3000)
	if err != nil || cbSettle.Status != api.OrderStatusSettled || cbSettle.Idempotent || cbSettle.NetCents != 1700 {
		t.Fatalf("callback settle failed: %+v err=%v", cbSettle, err)
	}
	cbReplay, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: cbOut.Charge.OrderID, EventID: "evt-ok-1", Status: "paid", AmountCents: 2000, Currency: "CNY",
	}, decNow+4000)
	if err != nil || !cbReplay.Idempotent || cbReplay.TxID != cbSettle.TxID {
		t.Fatalf("callback replay not idempotent: %+v err=%v", cbReplay, err)
	}

	// Monthly Dec board: anonymous sup-2 (#1, 2000, redacted identity), sup-1 (#2, 1000).
	decBoard, err := st.GetThankYouBoard(ctx, api.ThankYouQuery{
		Scope: api.ThankYouScopeWork, WorkKind: "video", WorkID: "vid-A", Period: api.ThankYouPeriodMonthly, MonthKey: "2026-12",
	})
	if err != nil || len(decBoard) != 2 || !decBoard[0].Anonymous || decBoard[0].SupporterAccountID != "" || decBoard[0].TotalCents != 2000 || decBoard[1].TotalCents != 1000 {
		t.Fatalf("unexpected Dec work board: %+v err=%v", decBoard, err)
	}
	// All-time board: sup-1 (#1, 2500 across Nov+Dec), anonymous sup-2 (#2, 2000).
	allBoard, err := st.GetThankYouBoard(ctx, api.ThankYouQuery{
		Scope: api.ThankYouScopeCreator, CreatorAccountID: "creator-1", Period: api.ThankYouPeriodAllTime,
	})
	if err != nil || len(allBoard) != 2 || allBoard[0].SupporterAccountID != "sup-1" || allBoard[0].TotalCents != 2500 || allBoard[0].ChargeCount != 2 {
		t.Fatalf("unexpected all-time creator board: %+v err=%v", allBoard, err)
	}
}

func TestMongoSponsorshipLifecycleAndWorkerSweep(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	t0 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).UnixMilli()

	// Create Bronze (rank 1) & Gold (rank 2, AllowOriginalDownload=true).
	bronze, err := st.CreateSponsorshipTier(ctx, api.CreateTierInput{
		CreatorAccountID: "creator-s", CreatorUID: 300, Name: "Bronze", PriceCents: 1000, Rank: 1, Perks: []string{"Badge"}, Now: t0,
	})
	if err != nil {
		t.Fatal(err)
	}
	gold, err := st.CreateSponsorshipTier(ctx, api.CreateTierInput{
		CreatorAccountID: "creator-s", CreatorUID: 300, Name: "Gold", PriceCents: 3000, Rank: 2, AllowOriginalDownload: true, Perks: []string{"Badge", "4K RAW"}, Now: t0,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Duplicate rank fails.
	if _, err := st.CreateSponsorshipTier(ctx, api.CreateTierInput{
		CreatorAccountID: "creator-s", CreatorUID: 300, Name: "Dup", PriceCents: 1500, Rank: 1, Now: t0,
	}); !errors.Is(err, api.ErrTierRankConflict) {
		t.Fatalf("expected ErrTierRankConflict, got %v", err)
	}

	// Fund subA (enough for initial + auto-renew) and subB (only enough for initial).
	if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{TargetAccountID: "sub-A", AmountCents: 5000, IdempotencyKey: "seed-subA", Now: t0}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{TargetAccountID: "sub-B", AmountCents: 1000, IdempotencyKey: "seed-subB", Now: t0}); err != nil {
		t.Fatal(err)
	}

	resA, err := st.SubscribeSponsorship(ctx, api.SubscribeInput{
		SubscriberAccountID: "sub-A", SubscriberUID: 401, CreatorAccountID: "creator-s", CreatorUID: 300,
		TierID: bronze.TierID, AutoRenew: true, IdempotencyKey: "subA-1", Now: t0,
	})
	if err != nil || resA.Sponsorship.Status != api.SponsorshipStatusActive {
		t.Fatalf("subA subscribe failed: %+v err=%v", resA, err)
	}
	// Upgrade subA to Gold.
	resAUp, err := st.SubscribeSponsorship(ctx, api.SubscribeInput{
		SubscriberAccountID: "sub-A", SubscriberUID: 401, CreatorAccountID: "creator-s", CreatorUID: 300,
		TierID: gold.TierID, AutoRenew: true, IdempotencyKey: "subA-up", Now: t0 + 1000,
	})
	if err != nil || resAUp.Sponsorship.TierRank != 2 || !resAUp.Sponsorship.AllowOriginalDownload {
		t.Fatalf("subA upgrade failed: %+v err=%v", resAUp, err)
	}
	// Cannot delete tier with active subscribers.
	if err := st.DeleteSponsorshipTier(ctx, "creator-s", gold.TierID); !errors.Is(err, api.ErrTierHasSubscribers) {
		t.Fatalf("expected ErrTierHasSubscribers, got %v", err)
	}

	if _, err := st.SubscribeSponsorship(ctx, api.SubscribeInput{
		SubscriberAccountID: "sub-B", SubscriberUID: 402, CreatorAccountID: "creator-s", CreatorUID: 300,
		TierID: bronze.TierID, AutoRenew: true, IdempotencyKey: "subB-1", Now: t0,
	}); err != nil {
		t.Fatal(err)
	}
	// Top up subA so auto-renew of Gold (3000) succeeds (currently has 5000-1000-3000=1000 -> add 2500).
	if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{TargetAccountID: "sub-A", AmountCents: 2500, IdempotencyKey: "seed-subA-2", Now: t0 + 2000}); err != nil {
		t.Fatal(err)
	}

	// Advance clock past 30 days: sub-A auto-renews, sub-B (0 balance) moves to grace_period!
	t31 := t0 + 31*millisPerDay
	sweep1, err := st.SweepExpiringSponsorships(ctx, t31)
	if err != nil || sweep1.AutoRenewed != 1 || sweep1.MovedToGrace != 1 || sweep1.Expired != 0 {
		t.Fatalf("unexpected sweep1: %+v err=%v", sweep1, err)
	}
	// During grace period, sub-B STILL has access!
	if subBAccess, ok, err := st.GetActiveSponsorshipForAccess(ctx, "sub-B", "creator-s", t31+millisPerDay); err != nil || !ok || subBAccess.Status != api.SponsorshipStatusGracePeriod {
		t.Fatalf("expected sub-B access allowed during grace period, got ok=%v sub=%+v err=%v", ok, subBAccess, err)
	}

	// Advance clock past 7-day grace window -> sub-B expires and loses access!
	t40 := t31 + 8*millisPerDay
	sweep2, err := st.SweepExpiringSponsorships(ctx, t40)
	if err != nil || sweep2.Expired != 1 {
		t.Fatalf("unexpected sweep2: %+v err=%v", sweep2, err)
	}
	if _, ok, err := st.GetActiveSponsorshipForAccess(ctx, "sub-B", "creator-s", t40); err != nil || ok {
		t.Fatalf("expected sub-B access denied after expiration, got ok=%v err=%v", ok, err)
	}

	// Cancel sub-A and verify access revoked, then manually renew!
	canceled, err := st.CancelSponsorship(ctx, "sub-A", resAUp.Sponsorship.SponsorshipID, t40)
	if err != nil || canceled.Status != api.SponsorshipStatusCanceled || canceled.AutoRenew {
		t.Fatalf("cancel failed: %+v err=%v", canceled, err)
	}
	if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{TargetAccountID: "sub-A", AmountCents: 3000, IdempotencyKey: "seed-subA-3", Now: t40}); err != nil {
		t.Fatal(err)
	}
	renewed, err := st.RenewSponsorship(ctx, "sub-A", resAUp.Sponsorship.SponsorshipID, "subA-manual-renew", t40+1000)
	if err != nil || renewed.Sponsorship.Status != api.SponsorshipStatusActive || !renewed.Sponsorship.AutoRenew {
		t.Fatalf("manual renew failed: %+v err=%v", renewed, err)
	}
}

func TestMongoSplitAgreementHandshakeIncentivesAntiFraudAndLifecycle(t *testing.T) {
	trust := stubTrustReader{factors: map[string]float64{
		"video:v-collab": 1.0,  // clean
		"video:v-fraud":  0.25, // 75% fraud discount
		"video:v-low":    1.0,  // below min quality score
	}}
	videos := stubVideoAccess{videos: map[string]VideoAccessInfo{
		"v-collab": {
			VideoUUID:       "v-collab",
			AuthorAccountID: "author-1",
			CoCreatorIDs:    []string{"co-2", "co-3"},
		},
	}}
	cfg := stubRuntimeCfg{raw: []byte(`{
		"incentivePoolCentsPerPeriod": 10000,
		"incentiveWatchWeight": 1.0,
		"incentiveInteractionWeight": 25.0,
		"incentiveMinQualityScore": 10.0,
		"platformCommissionBps": 1500
	}`)}

	ctx, _, st := newTestStore(t, Dependencies{
		RuntimeCfg:   cfg,
		TrustSignals: trust,
		Videos:       videos,
	})
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC).UnixMilli()

	// Reject unauthorized third-party split participant via videos.access@1.
	if _, err := st.ProposeSplitAgreement(ctx, api.ProposeSplitInput{
		WorkKind: "video", WorkID: "v-collab", ProposerAccountID: "author-1",
		Rules: []api.SplitRuleWithAcceptance{
			{AccountID: "author-1", Role: "director", ShareBps: 5000},
			{AccountID: "intruder", Role: "fake", ShareBps: 5000},
		},
		Now: now,
	}); !errors.Is(err, api.ErrInvalidSplitParty) {
		t.Fatalf("expected ErrInvalidSplitParty, got %v", err)
	}

	// Reject sum != 10000.
	if _, err := st.ProposeSplitAgreement(ctx, api.ProposeSplitInput{
		WorkKind: "video", WorkID: "v-collab", ProposerAccountID: "author-1",
		Rules: []api.SplitRuleWithAcceptance{
			{AccountID: "author-1", Role: "director", ShareBps: 5000},
			{AccountID: "co-2", Role: "editor", ShareBps: 4000},
		},
		Now: now,
	}); !errors.Is(err, api.ErrInvalidSplitRules) {
		t.Fatalf("expected ErrInvalidSplitRules, got %v", err)
	}

	// Propose 3-way split (3334 / 3333 / 3333 bps) -> pending_acceptance until co-2 and co-3 accept!
	ag, err := st.ProposeSplitAgreement(ctx, api.ProposeSplitInput{
		WorkKind: "video", WorkID: "v-collab", ProposerAccountID: "author-1",
		Rules: []api.SplitRuleWithAcceptance{
			{AccountID: "author-1", Role: "director", ShareBps: 3334},
			{AccountID: "co-2", Role: "editor", ShareBps: 3333},
			{AccountID: "co-3", Role: "music", ShareBps: 3333},
		},
		Now: now,
	})
	if err != nil || ag.Status != api.SplitStatusPendingAcceptance {
		t.Fatalf("ProposeSplitAgreement failed: %+v err=%v", ag, err)
	}

	// Partial acceptance by co-2 keeps status pending_acceptance.
	ag2, err := st.RespondSplitAgreement(ctx, ag.AgreementID, "co-2", true, now+1000)
	if err != nil || ag2.Status != api.SplitStatusPendingAcceptance {
		t.Fatalf("expected still pending_acceptance after 2/3, got %+v err=%v", ag2, err)
	}
	// Final acceptance by co-3 activates agreement!
	ag3, err := st.RespondSplitAgreement(ctx, ag.AgreementID, "co-3", true, now+2000)
	if err != nil || ag3.Status != api.SplitStatusActive || ag3.ActivatedAt == 0 {
		t.Fatalf("expected active after 3/3 accept, got %+v err=%v", ag3, err)
	}

	// Test exact-cent split on a 100-cent tip (15 fee, 85 net -> 29 + 28 + 28 = 85 cents!).
	if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{TargetAccountID: "tipper-1", AmountCents: 1000, IdempotencyKey: "seed-tipper", Now: now}); err != nil {
		t.Fatal(err)
	}
	tipRes, err := st.ChargeBuyer(ctx, api.ChargeBuyerInput{
		BuyerAccountID: "tipper-1", RecipientAccountID: "author-1",
		WorkKind: "video", WorkID: "v-collab", Category: api.CategoryTipCharge,
		AmountCents: 100, Currency: "CNY", CommissionBps: 1500, IdempotencyKey: "split-tip-1", Now: now + 3000,
	})
	if err != nil || !tipRes.SplitApplied || tipRes.NetCents != 85 {
		t.Fatalf("split charge failed: %+v err=%v", tipRes, err)
	}

	// Verify exact conservation across all 3 co-creators!
	var tipSum int64
	for _, acct := range []string{"author-1", "co-2", "co-3"} {
		w, _, _, wErr := st.GetWalletAndLedger(ctx, api.WalletLedgerQuery{AccountID: acct, Currency: "CNY"})
		if wErr != nil {
			t.Fatal(wErr)
		}
		tipSum += w.EarningsAvailableCents
	}
	if tipSum != 85 {
		t.Fatalf("split cent conservation violated: sum=%d want=85", tipSum)
	}

	// Propose a replacement agreement while active exists -> active remains active if replacement rejected.
	agNew, err := st.ProposeSplitAgreement(ctx, api.ProposeSplitInput{
		WorkKind: "video", WorkID: "v-collab", ProposerAccountID: "author-1",
		Rules: []api.SplitRuleWithAcceptance{
			{AccountID: "author-1", Role: "director", ShareBps: 6000},
			{AccountID: "co-2", Role: "editor", ShareBps: 4000},
		},
		Now: now + 4000,
	})
	if err != nil || agNew.Status != api.SplitStatusPendingAcceptance {
		t.Fatalf("second proposal failed: %+v err=%v", agNew, err)
	}
	rej, err := st.RespondSplitAgreement(ctx, agNew.AgreementID, "co-2", false, now+4500)
	if err != nil || rej.Status != api.SplitStatusRejected {
		t.Fatalf("reject failed: %+v err=%v", rej, err)
	}
	view, err := st.GetWorkSplitAgreement(ctx, "video", "v-collab")
	if err != nil || view.Active == nil || view.Active.AgreementID != ag.AgreementID {
		t.Fatalf("original active agreement should remain active after rejected proposal: %+v err=%v", view, err)
	}

	// §14.1 Item 3: Traffic-Sharing Incentive Settlement with Anti-Fraud & Co-Creator Split Routing!
	// v-collab: raw = 300*1 + 0*25 = 300, fraud=1.0 -> adjusted=300 (75% of total 400 -> 7500 cents -> split 3334/3333/3333 -> 2500/2500/2500!)
	// v-fraud:  raw = 400*1 + 0*25 = 400, fraud=0.25 -> adjusted=100 (25% of total 400 -> 2500 cents to fraud-creator)
	// v-low:    raw = 5*1 + 0 = 5 < minScore(10) -> excluded!
	upserted, err := st.UpsertWorkTelemetry(ctx, "2026-11", api.TelemetryModeReplace, []api.WorkTelemetryItem{
		{WorkKind: "video", WorkID: "v-collab", CreatorAccountID: "author-1", EffectiveCompletionSeconds: 300, WeightedInteractions: 0},
		{WorkKind: "video", WorkID: "v-fraud", CreatorAccountID: "creator-fraud", EffectiveCompletionSeconds: 400, WeightedInteractions: 0},
		{WorkKind: "video", WorkID: "v-low", CreatorAccountID: "creator-low", EffectiveCompletionSeconds: 5, WeightedInteractions: 0},
	}, now+5000)
	if err != nil || upserted != 3 {
		t.Fatalf("UpsertWorkTelemetry failed: upserted=%d err=%v", upserted, err)
	}

	run, err := st.RunIncentiveSettlement(ctx, "2026-11", "admin:test", now+6000)
	if err != nil || run.DistributedCents != 10000 || run.EligibleWorkCount != 2 || run.ExcludedWorkCount != 1 || run.SettledCreatorCount != 4 || run.Idempotent {
		t.Fatalf("unexpected incentive run: %+v err=%v", run, err)
	}
	// Replay must be idempotent without double crediting.
	runReplay, err := st.RunIncentiveSettlement(ctx, "2026-11", "admin:test", now+7000)
	if err != nil || !runReplay.Idempotent || runReplay.RunID != run.RunID {
		t.Fatalf("incentive run replay not idempotent: %+v err=%v", runReplay, err)
	}

	// Verify fraud-penalized creator received exact 2500 cents (not 5714!).
	fraudStmts, _, err := st.ListCreatorIncentiveStatements(ctx, "creator-fraud", 1, 10)
	if err != nil || len(fraudStmts) != 1 || fraudStmts[0].TotalPayoutCents != 2500 || fraudStmts[0].WorkBreakdown[0].FraudFactor != 0.25 {
		t.Fatalf("unexpected fraud creator statement: %+v err=%v", fraudStmts, err)
	}
	// Verify co-creators received split incentive shares summing strictly to 7500 cents!
	var collabIncSum int64
	for _, acct := range []string{"author-1", "co-2", "co-3"} {
		stmts, _, sErr := st.ListCreatorIncentiveStatements(ctx, acct, 1, 10)
		if sErr != nil || len(stmts) != 1 {
			t.Fatalf("missing incentive statement for %s: %+v err=%v", acct, stmts, sErr)
		}
		collabIncSum += stmts[0].TotalPayoutCents
	}
	if collabIncSum != 7500 {
		t.Fatalf("collab incentive split sum=%d, want 7500", collabIncSum)
	}
	// Verify split ledger contains both tip and incentive entries for co-2.
	splitRows, splitTotal, err := st.ListCreatorSplitLedger(ctx, api.SplitLedgerQuery{RecipientAccountID: "co-2", Page: 1, PageSize: 20})
	if err != nil || splitTotal != 2 || len(splitRows) != 2 {
		t.Fatalf("expected 2 split ledger entries for co-2, got total=%d rows=%+v err=%v", splitTotal, splitRows, err)
	}

	// Analytics collector daily revenue excludes admin top-ups and includes settled tip (100 cents).
	dayMetrics, err := st.CollectDayRevenueMetrics(ctx, "2026-12-08")
	if err != nil || dayMetrics.GrossCents != 100 || dayMetrics.PlatformFeeCents != 15 {
		t.Fatalf("unexpected day revenue metrics: %+v err=%v", dayMetrics, err)
	}

	// GDPR Export & Account Cleanup.
	exp, err := st.ExportAccountData(ctx, "author-1")
	if err != nil || len(exp.Wallets) == 0 || len(exp.IncentiveStatements) != 1 || len(exp.SplitAgreements) == 0 {
		t.Fatalf("unexpected export bundle: %+v err=%v", exp, err)
	}
	if err := st.CleanupAccountData(ctx, "tipper-1", now+8000); err != nil {
		t.Fatalf("CleanupAccountData failed: %v", err)
	}
}

func TestDatastoreOutboxEventsAndAtomicRollback(t *testing.T) {
	events := &captureEvents{}
	cfg := stubRuntimeCfg{raw: []byte(`{
		"incentivePoolCentsPerPeriod": 5000,
		"incentiveWatchWeight": 1.0,
		"incentiveMinQualityScore": 1.0,
		"platformCommissionBps": 1000
	}`)}
	ctx, _, st := newTestStore(t, Dependencies{
		Events:     events,
		RuntimeCfg: cfg,
	})
	adapter := &checkout.Adapter{}
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC).UnixMilli()

	// Seed buyer wallet.
	if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{
		TargetAccountID: "ev-buyer", AmountCents: 10000, Currency: "CNY", IdempotencyKey: "ev-topup", Now: now,
	}); err != nil {
		t.Fatal(err)
	}

	// Activate a 2-way split on video v-ev.
	ag, err := st.ProposeSplitAgreement(ctx, api.ProposeSplitInput{
		WorkKind: "video", WorkID: "v-ev", ProposerAccountID: "ev-author",
		Rules: []api.SplitRuleWithAcceptance{
			{AccountID: "ev-author", Role: "host", ShareBps: 6000},
			{AccountID: "ev-co", Role: "editor", ShareBps: 4000},
		},
		Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.RespondSplitAgreement(ctx, ag.AgreementID, "ev-co", true, now+100); err != nil {
		t.Fatal(err)
	}

	// 1. ChargeBuyer with split emits BOTH commerce.order.settled and commerce.split.distributed inside WithinTx.
	if _, err := st.ChargeBuyer(ctx, api.ChargeBuyerInput{
		BuyerAccountID: "ev-buyer", RecipientAccountID: "ev-author",
		WorkKind: "video", WorkID: "v-ev", Category: api.CategoryTipCharge,
		AmountCents: 1000, Currency: "CNY", CommissionBps: 1000,
		IdempotencyKey: "ev-charge-1", Now: now + 200,
	}); err != nil {
		t.Fatal(err)
	}
	settledN, settledInTx := events.count("commerce.order.settled")
	splitN, splitInTx := events.count("commerce.split.distributed")
	if settledN != 1 || !settledInTx {
		t.Fatalf("expected 1 in-tx commerce.order.settled after ChargeBuyer, got count=%d inTx=%v", settledN, settledInTx)
	}
	if splitN != 1 || !splitInTx {
		t.Fatalf("expected 1 in-tx commerce.split.distributed after split ChargeBuyer, got count=%d inTx=%v", splitN, splitInTx)
	}

	// 2. Escrow freeze + release emits commerce.order.settled inside WithinTx.
	if _, err := st.FreezeEscrow(ctx, api.EscrowFreezeInput{
		EscrowID: "ev-esc", PayerAccountID: "ev-buyer", Category: "brand_deal", RefID: "deal-1",
		AmountCents: 500, Currency: "CNY", IdempotencyKey: "ev-frz-1", Now: now + 300,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ReleaseEscrow(ctx, api.EscrowReleaseInput{
		EscrowID: "ev-esc", RecipientAccountID: "ev-author", CommissionBps: 1000,
		AmountCents: 500, IdempotencyKey: "ev-rel-1", Now: now + 400,
	}); err != nil {
		t.Fatal(err)
	}
	settledN, settledInTx = events.count("commerce.order.settled")
	if settledN != 2 || !settledInTx {
		t.Fatalf("expected 2 in-tx commerce.order.settled after ReleaseEscrow, got count=%d inTx=%v", settledN, settledInTx)
	}

	// 3. Callback settlement emits commerce.order.settled inside WithinTx.
	cbOut, err := st.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID: "ev-buyer", RecipientAccountID: "ev-author",
		AmountCents: 800, PayMode: api.PayModeCallback, IdempotencyKey: "ev-cb-1", Now: now + 500,
	}, adapter)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: cbOut.Charge.OrderID, EventID: "ev-gw-1", Status: "paid", AmountCents: 800, Currency: "CNY",
	}, now+600); err != nil {
		t.Fatal(err)
	}
	settledN, settledInTx = events.count("commerce.order.settled")
	if settledN != 3 || !settledInTx {
		t.Fatalf("expected 3 in-tx commerce.order.settled after ProcessPaymentCallback, got count=%d inTx=%v", settledN, settledInTx)
	}

	// 4. Incentive settlement with split emits commerce.split.distributed inside WithinTx.
	if _, err := st.UpsertWorkTelemetry(ctx, "2026-10", api.TelemetryModeReplace, []api.WorkTelemetryItem{
		{WorkKind: "video", WorkID: "v-ev", CreatorAccountID: "ev-author", EffectiveCompletionSeconds: 100},
	}, now+700); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RunIncentiveSettlement(ctx, "2026-10", "admin:ev", now+800); err != nil {
		t.Fatal(err)
	}
	splitN, splitInTx = events.count("commerce.split.distributed")
	if splitN != 2 || !splitInTx {
		t.Fatalf("expected 2 in-tx commerce.split.distributed after incentive run, got count=%d inTx=%v", splitN, splitInTx)
	}

	// Verify all emitted payloads are valid JSON.
	for _, it := range events.items {
		var m map[string]any
		if err := json.Unmarshal(it.Event.Payload, &m); err != nil {
			t.Fatalf("invalid JSON payload for topic %s: %v", it.Event.Topic, err)
		}
	}

	// 5. Outbox failure rolls back the settlement atomically (buyer balance unchanged).
	balBefore, err := st.GetWalletBalance(ctx, "ev-buyer", "CNY")
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("outbox unavailable")
	events.mu.Lock()
	events.failOn = "commerce.order.settled"
	events.failErr = boom
	events.mu.Unlock()
	if _, err := st.ChargeBuyer(ctx, api.ChargeBuyerInput{
		BuyerAccountID: "ev-buyer", RecipientAccountID: "ev-author",
		Category: api.CategoryTipCharge, AmountCents: 500, Currency: "CNY",
		IdempotencyKey: "ev-rollback-1", Now: now + 900,
	}); !errors.Is(err, boom) {
		t.Fatalf("expected outbox error %v, got %v", boom, err)
	}
	balAfter, err := st.GetWalletBalance(ctx, "ev-buyer", "CNY")
	if err != nil {
		t.Fatal(err)
	}
	if balAfter != balBefore {
		t.Fatalf("atomic rollback failed: balance before=%d after=%d", balBefore, balAfter)
	}
}

func TestChargeReplayBindsSplitAndRecipient(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{TargetAccountID: "buyer", AmountCents: 1000, IdempotencyKey: "initial"}); err != nil {
		t.Fatal(err)
	}
	in := api.ChargeBuyerInput{BuyerAccountID: "buyer", RecipientAccountID: "author", AmountCents: 100, Category: api.CategoryTipCharge, Currency: "CNY", IdempotencyKey: "tip", ExtraSplit: []api.SettlementLeg{{RecipientAccountID: "a", AmountCents: 40}, {RecipientAccountID: "b", AmountCents: 60}}}
	if _, err := st.ChargeBuyer(ctx, in); err != nil {
		t.Fatal(err)
	}
	in.ExtraSplit[0], in.ExtraSplit[1] = in.ExtraSplit[1], in.ExtraSplit[0]
	if result, err := st.ChargeBuyer(ctx, in); err != nil || !result.Idempotent {
		t.Fatalf("replay: %+v %v", result, err)
	}
	in.RecipientAccountID = "other"
	if _, err := st.ChargeBuyer(ctx, in); !errors.Is(err, api.ErrIdempotencyConflict) {
		t.Errorf("changed payee accepted: %v", err)
	}
	in.RecipientAccountID = "author"
	in.ExtraSplit[0].RecipientAccountID = "c"
	if _, err := st.ChargeBuyer(ctx, in); !errors.Is(err, api.ErrIdempotencyConflict) {
		t.Errorf("changed split accepted: %v", err)
	}
}

func TestPaymentCallbackRefundStatusAndReplayHardening(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	now := int64(1820000000000)

	// 1. Unknown callback status must be rejected, NEVER fall through to "paid".
	ch1, err := st.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID: "buyer-1", BuyerUID: 1, RecipientAccountID: "creator-1", RecipientUID: 2,
		AmountCents: 1000, Currency: "CNY", PayMode: api.PayModeCallback, IdempotencyKey: "cb-unknown-1", Now: now,
	}, &checkout.Adapter{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: ch1.Charge.OrderID, EventID: "evt-unknown-1", Status: "chargeback_unknown",
		AmountCents: 1000, Currency: "CNY", Provider: "internal_prepaid", ProviderTxID: "ptx-1",
	}, now+100); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("unknown callback status must return ErrInvalidInput, got %v", err)
	}

	// 2. Settling order with "paid", then replaying same eventId with mismatched amount/status must return ErrIdempotencyConflict.
	paidRes, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: ch1.Charge.OrderID, EventID: "evt-paid-1", Status: "paid",
		AmountCents: 1000, Currency: "CNY", Provider: "internal_prepaid", ProviderTxID: "ptx-paid-1",
	}, now+200)
	if err != nil || paidRes.Status != api.OrderStatusSettled {
		t.Fatalf("paid callback: %+v err=%v", paidRes, err)
	}
	if _, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: ch1.Charge.OrderID, EventID: "evt-paid-1", Status: "failed",
		AmountCents: 9999, Currency: "CNY", Provider: "other", ProviderTxID: "ptx-other",
	}, now+250); !errors.Is(err, api.ErrIdempotencyConflict) {
		t.Fatalf("mismatched callbackEventId replay must return ErrIdempotencyConflict, got %v", err)
	}

	// 3. Refund callback on already-settled order must reverse earnings & mark order refunded.
	refRes, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: ch1.Charge.OrderID, EventID: "evt-refund-1", Status: "refunded",
		AmountCents: 1000, Currency: "CNY", Provider: "internal_prepaid", ProviderTxID: "ptx-paid-1",
	}, now+300)
	if err != nil || refRes.Status != api.OrderStatusRefunded || refRes.Idempotent {
		t.Fatalf("settled order refund callback failed: %+v err=%v", refRes, err)
	}
	wallet, _, _, err := st.GetWalletAndLedger(ctx, api.WalletLedgerQuery{AccountID: "creator-1", Currency: "CNY"})
	if err != nil || wallet.EarningsAvailableCents != 0 {
		t.Fatalf("expected creator earnings reversed to 0, got %+v err=%v", wallet, err)
	}
	// Replay of refundEventId returns idempotent success without double-debiting creator earnings.
	refReplay, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: ch1.Charge.OrderID, EventID: "evt-refund-1", Status: "refunded",
		AmountCents: 1000, Currency: "CNY", Provider: "internal_prepaid", ProviderTxID: "ptx-paid-1",
	}, now+350)
	if err != nil || !refReplay.Idempotent || refReplay.Status != api.OrderStatusRefunded {
		t.Fatalf("refund replay failed: %+v err=%v", refReplay, err)
	}
	wallet, _, _, err = st.GetWalletAndLedger(ctx, api.WalletLedgerQuery{AccountID: "creator-1", Currency: "CNY"})
	if err != nil || wallet.EarningsAvailableCents != 0 {
		t.Fatalf("expected creator earnings still 0 after replay, got %+v err=%v", wallet, err)
	}
}

func TestRefundInsufficientEarningsPolicyAndLegacyReplayCompat(t *testing.T) {
	// 1. Default allow_negative policy debits creator earnings negative when withdrawn.
	ctx, ds, stAllow := newTestStore(t, Dependencies{
		RuntimeCfg: stubRuntimeCfg{raw: []byte(`{"refundInsufficientEarningsPolicy":"allow_negative"}`)},
	})
	now := int64(1821000000000)
	chA, err := stAllow.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID: "b-neg", BuyerUID: 11, RecipientAccountID: "c-neg", RecipientUID: 12,
		AmountCents: 1000, Currency: "CNY", PayMode: api.PayModeCallback, IdempotencyKey: "neg-1", Now: now,
	}, &checkout.Adapter{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stAllow.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: chA.Charge.OrderID, EventID: "ev-neg-paid", Status: "paid",
		AmountCents: 1000, Currency: "CNY", Provider: "internal_prepaid", ProviderTxID: "ptx-neg",
	}, now+10); err != nil {
		t.Fatal(err)
	}
	// Simulate creator withdrawing all earnings.
	walletCol := ds.Collection(colWallets)
	if _, err := walletCol.UpdateOne(ctx, datastore.Eq("_id", walletKey("c-neg", "CNY")), datastore.NewMutation().Set("earningsAvailableCents", int64(0)), false); err != nil {
		t.Fatal(err)
	}
	resNeg, err := stAllow.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		OrderID: chA.Charge.OrderID, EventID: "ev-neg-ref", Status: "refunded",
		AmountCents: 1000, Currency: "CNY", Provider: "internal_prepaid", ProviderTxID: "ptx-neg",
	}, now+20)
	if err != nil || resNeg.Status != api.OrderStatusRefunded {
		t.Fatalf("allow_negative refund failed: %+v err=%v", resNeg, err)
	}
	wNeg, _, _, err := stAllow.GetWalletAndLedger(ctx, api.WalletLedgerQuery{AccountID: "c-neg", Currency: "CNY"})
	if err != nil || wNeg.EarningsAvailableCents >= 0 || wNeg.EarningsWithdrawalFrozen {
		t.Fatalf("expected negative unfrozen creator earnings under allow_negative, got %+v err=%v", wNeg, err)
	}

	// 2. manual_review policy opens refund_disputed, freezes creator withdrawal, and resolves via complete_refund / dismiss.
	ctxM, dsM, stMan := newTestStore(t, Dependencies{
		RuntimeCfg: stubRuntimeCfg{raw: []byte(`{"refundInsufficientEarningsPolicy":"manual_review"}`)},
	})
	makeDisputed := func(suffix string) string {
		ch, err := stMan.CreateCharge(ctxM, api.CreateChargeInput{
			BuyerAccountID: "b-man", BuyerUID: 21, RecipientAccountID: "c-man", RecipientUID: 22,
			AmountCents: 1000, Currency: "CNY", PayMode: api.PayModeCallback, IdempotencyKey: "man-" + suffix, Now: now,
		}, &checkout.Adapter{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := stMan.ProcessPaymentCallback(ctxM, billing.CallbackVerification{
			OrderID: ch.Charge.OrderID, EventID: "ev-man-paid-" + suffix, Status: "paid",
			AmountCents: 1000, Currency: "CNY", Provider: "internal_prepaid", ProviderTxID: "ptx-man-" + suffix,
		}, now+10); err != nil {
			t.Fatal(err)
		}
		wCol := dsM.Collection(colWallets)
		if _, err := wCol.UpdateOne(ctxM, datastore.Eq("_id", walletKey("c-man", "CNY")), datastore.NewMutation().Set("earningsAvailableCents", int64(0)), false); err != nil {
			t.Fatal(err)
		}
		out, err := stMan.ProcessPaymentCallback(ctxM, billing.CallbackVerification{
			OrderID: ch.Charge.OrderID, EventID: "ev-man-ref-" + suffix, Status: "refunded",
			AmountCents: 1000, Currency: "CNY", Provider: "internal_prepaid", ProviderTxID: "ptx-man-" + suffix,
		}, now+20)
		if err != nil || out.Status != api.OrderStatusRefundDisputed {
			t.Fatalf("manual_review dispute open failed (%s): %+v err=%v", suffix, out, err)
		}
		return ch.Charge.OrderID
	}
	ordComplete := makeDisputed("1")
	ordDismiss := makeDisputed("2")

	disputes, total, err := stMan.ListRefundDisputes(ctxM, 1, 20)
	if err != nil || total != 2 || len(disputes) != 2 {
		t.Fatalf("expected 2 refund disputes, got len=%d total=%d err=%v", len(disputes), total, err)
	}
	wMan, _, _, err := stMan.GetWalletAndLedger(ctxM, api.WalletLedgerQuery{AccountID: "c-man", Currency: "CNY"})
	if err != nil || !wMan.EarningsWithdrawalFrozen || wMan.DisputedRefundCount != 2 || wMan.DisputedEarningsCents != 1700 {
		t.Fatalf("expected creator wallet frozen with 2 disputes (1700 cents net), got %+v err=%v", wMan, err)
	}

	// Resolve first dispute via complete_refund: still 1 dispute left so wallet remains frozen.
	resComp, err := stMan.ResolveRefundDispute(ctxM, api.ResolveRefundDisputeInput{
		OrderID: ordComplete, Action: api.RefundDisputeActionComplete, Now: now + 30,
	})
	if err != nil || resComp.Status != api.OrderStatusRefunded {
		t.Fatalf("complete_refund failed: %+v err=%v", resComp, err)
	}
	wMan, _, _, err = stMan.GetWalletAndLedger(ctxM, api.WalletLedgerQuery{AccountID: "c-man", Currency: "CNY"})
	if err != nil || !wMan.EarningsWithdrawalFrozen || wMan.DisputedRefundCount != 1 || wMan.EarningsAvailableCents != -850 {
		t.Fatalf("expected wallet still frozen (1 dispute left, -850 earnings), got %+v err=%v", wMan, err)
	}

	// Resolve second dispute via dismiss: restores settled and unfreezes wallet.
	resDis, err := stMan.ResolveRefundDispute(ctxM, api.ResolveRefundDisputeInput{
		OrderID: ordDismiss, Action: api.RefundDisputeActionDismiss, Now: now + 40,
	})
	if err != nil || resDis.Status != api.OrderStatusSettled {
		t.Fatalf("dismiss failed: %+v err=%v", resDis, err)
	}
	wMan, _, _, err = stMan.GetWalletAndLedger(ctxM, api.WalletLedgerQuery{AccountID: "c-man", Currency: "CNY"})
	if err != nil || wMan.EarningsWithdrawalFrozen || wMan.DisputedRefundCount != 0 || wMan.DisputedEarningsCents != 0 {
		t.Fatalf("expected wallet unfrozen after resolving all disputes, got %+v err=%v", wMan, err)
	}

	// 3. Backward-compatible legacy split order (extraSplitHash == "") and legacy escrowOpDoc (requestedAmount omitted).
	if _, err := stAllow.AdminCreditWallet(ctx, api.AdminCreditInput{
		TargetAccountID: "b-leg", AmountCents: 5000, Currency: "CNY", IdempotencyKey: "leg-topup", Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	splitIn := api.ChargeBuyerInput{
		BuyerAccountID: "b-leg", RecipientAccountID: "c-leg", Category: api.CategoryTipCharge,
		AmountCents: 1000, Currency: "CNY", CommissionBps: 0,
		ExtraSplit:     []api.SettlementLeg{{RecipientAccountID: "c-leg", AmountCents: 600}, {RecipientAccountID: "co-leg", AmountCents: 400}},
		IdempotencyKey: "leg-split-1", Now: now + 50,
	}
	firstSplit, err := stAllow.ChargeBuyer(ctx, splitIn)
	if err != nil {
		t.Fatal(err)
	}
	ordCol := ds.Collection(colPaymentOrders)
	if _, err := ordCol.UpdateOne(ctx, datastore.Eq("_id", firstSplit.OrderID), datastore.NewMutation().Unset("extraSplitHash"), false); err != nil {
		t.Fatal(err)
	}
	replaySplit, err := stAllow.ChargeBuyer(ctx, splitIn)
	if err != nil || !replaySplit.Idempotent {
		t.Fatalf("legacy split order without extraSplitHash must replay idempotently, got %+v err=%v", replaySplit, err)
	}

	if _, err := stAllow.FreezeEscrow(ctx, api.EscrowFreezeInput{
		EscrowID: "esc-leg", PayerAccountID: "b-leg", Category: "deal", RefID: "r1",
		AmountCents: 400, Currency: "CNY", IdempotencyKey: "esc-leg-frz", Now: now + 60,
	}); err != nil {
		t.Fatal(err)
	}
	// Mismatched refID on FreezeEscrow replay must fail with ErrIdempotencyConflict.
	if _, err := stAllow.FreezeEscrow(ctx, api.EscrowFreezeInput{
		EscrowID: "esc-leg", PayerAccountID: "b-leg", Category: "deal", RefID: "r2",
		AmountCents: 400, Currency: "CNY", IdempotencyKey: "esc-leg-frz", Now: now + 61,
	}); !errors.Is(err, api.ErrIdempotencyConflict) {
		t.Fatalf("FreezeEscrow replay with mismatched refId must return ErrIdempotencyConflict, got %v", err)
	}
	relIn := api.EscrowReleaseInput{
		EscrowID: "esc-leg", RecipientAccountID: "c-leg", AmountCents: 400, CommissionBps: 0,
		IdempotencyKey: "esc-leg-rel", Now: now + 70,
	}
	if _, err := stAllow.ReleaseEscrow(ctx, relIn); err != nil {
		t.Fatal(err)
	}
	escCol := ds.Collection(colEscrows)
	var escLegacy escrowDoc
	if err := escCol.FindOne(ctx, datastore.Eq("_id", "esc-leg"), datastore.FindOneOptions{}, &escLegacy); err != nil {
		t.Fatal(err)
	}
	for i := range escLegacy.Operations {
		escLegacy.Operations[i].RequestedAmount = nil
		escLegacy.Operations[i].Recipient = ""
	}
	if _, err := escCol.UpdateOne(ctx, datastore.Eq("_id", "esc-leg"), datastore.NewMutation().Set("operations", escLegacy.Operations), false); err != nil {
		t.Fatal(err)
	}
	replayRel, err := stAllow.ReleaseEscrow(ctx, relIn)
	if err != nil || !replayRel.Idempotent {
		t.Fatalf("legacy escrowOpDoc without requestedAmount must replay idempotently, got %+v err=%v", replayRel, err)
	}
}

func TestAccountScopedIdempotencyKeyPreventsCrossBuyerCollision(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	now := int64(1822000000000)

	for _, acct := range []string{"buyer-alpha", "buyer-beta"} {
		if _, err := st.AdminCreditWallet(ctx, api.AdminCreditInput{
			TargetAccountID: acct,
			AmountCents:     5000,
			Currency:        "CNY",
			IdempotencyKey:  "topup-" + acct,
			Now:             now,
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Buyer Alpha uses client-chosen idempotencyKey "client-req-001".
	chAlpha, err := st.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID:     "buyer-alpha",
		BuyerUID:           101,
		RecipientAccountID: "creator-x",
		RecipientUID:       201,
		AmountCents:        500,
		Currency:           "CNY",
		PayMode:            api.PayModeWallet,
		IdempotencyKey:     "client-req-001",
		Now:                now + 10,
	}, nil)
	if err != nil || chAlpha.Idempotent {
		t.Fatalf("alpha initial charge failed: %+v err=%v", chAlpha, err)
	}

	// Buyer Beta independently uses the exact same idempotencyKey "client-req-001" -> MUST NOT collide with Alpha!
	chBeta, err := st.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID:     "buyer-beta",
		BuyerUID:           102,
		RecipientAccountID: "creator-y",
		RecipientUID:       202,
		AmountCents:        800,
		Currency:           "CNY",
		PayMode:            api.PayModeWallet,
		IdempotencyKey:     "client-req-001",
		Now:                now + 20,
	}, nil)
	if err != nil || chBeta.Idempotent || chBeta.Charge.OrderID == chAlpha.Charge.OrderID {
		t.Fatalf("beta charge with identical idempotencyKey should succeed independently, got %+v err=%v", chBeta, err)
	}

	// Same buyer Alpha reusing "client-req-001" with altered amount MUST still fail with ErrIdempotencyConflict.
	if _, err := st.CreateCharge(ctx, api.CreateChargeInput{
		BuyerAccountID:     "buyer-alpha",
		BuyerUID:           101,
		RecipientAccountID: "creator-x",
		RecipientUID:       201,
		AmountCents:        900,
		Currency:           "CNY",
		PayMode:            api.PayModeWallet,
		IdempotencyKey:     "client-req-001",
		Now:                now + 30,
	}, nil); !errors.Is(err, api.ErrIdempotencyConflict) {
		t.Fatalf("expected ErrIdempotencyConflict for same buyer altered replay, got %v", err)
	}
}

type flakyCheckoutProvider struct {
	failErr error
	calls   int
}

func (p *flakyCheckoutProvider) Name() string { return "flaky-test" }

func (p *flakyCheckoutProvider) CreateIntent(_ context.Context, req billing.PaymentIntentRequest) (billing.PaymentIntent, error) {
	p.calls++
	if p.failErr != nil {
		return billing.PaymentIntent{}, p.failErr
	}
	return billing.PaymentIntent{
		Provider:    "flaky-test",
		ProviderRef: "pi-" + req.OrderID,
		OrderID:     req.OrderID,
		Status:      "pending",
		CheckoutURL: "https://pay.invalid/checkout/" + req.OrderID,
	}, nil
}

func (p *flakyCheckoutProvider) VerifyCallback(_ context.Context, _ billing.CallbackPayload) (billing.CallbackVerification, error) {
	return billing.CallbackVerification{}, errors.New("unused in test")
}

func TestRefundDecrementsAllTimeThankYouBoardAndCallbackIntentErrorAllowsRetry(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC).UnixMilli()

	// 1. Charge via callback payMode when checkoutProvider.CreateIntent fails:
	// must surface error (never swallow it) and allow idempotent retry to create the intent cleanly.
	provider := &flakyCheckoutProvider{failErr: errors.New("upstream gateway timeout")}
	cbInput := api.CreateChargeInput{
		BuyerAccountID:     "supporter-1",
		BuyerUID:           501,
		RecipientAccountID: "creator-ty",
		RecipientUID:       601,
		WorkKind:           "video",
		WorkID:             "vid-ty-1",
		AmountCents:        1000,
		Currency:           "CNY",
		PayMode:            api.PayModeCallback,
		Message:            "Great video!",
		IdempotencyKey:     "cb-charge-idem-1",
		Now:                now,
	}
	if _, err := st.CreateCharge(ctx, cbInput, provider); err == nil {
		t.Fatal("expected CreateCharge to return checkoutProvider.CreateIntent error, got nil")
	}

	// Retry with identical IdempotencyKey after gateway recovers -> succeeds with non-nil PaymentIntent!
	provider.failErr = nil
	cbOut, err := st.CreateCharge(ctx, cbInput, provider)
	if err != nil {
		t.Fatalf("expected idempotent retry after CreateIntent failure to succeed, got %v", err)
	}
	if !cbOut.Idempotent || cbOut.PaymentIntent == nil || cbOut.PaymentIntent.OrderID != cbOut.Charge.OrderID {
		t.Fatalf("expected recovered PaymentIntent on idempotent replay, got %+v", cbOut)
	}
	if provider.calls != 2 {
		t.Fatalf("expected 2 CreateIntent calls across failure + retry, got %d", provider.calls)
	}

	// 2. Settle the callback charge -> populates both monthly and all_time Thank-You leaderboards (creator + work).
	settleOut, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		Provider:        "flaky-test",
		EventID:         "evt-paid-1",
		ProviderTxID:    "ptx-1",
		OrderID:         cbOut.Charge.OrderID,
		Status:          "paid",
		AmountCents:     1000,
		Currency:        "CNY",
		SettledAtMillis: now + 1000,
	}, now+1000)
	if err != nil || settleOut.Status != api.OrderStatusSettled {
		t.Fatalf("ProcessPaymentCallback(paid) failed: %+v err=%v", settleOut, err)
	}

	creatorAllBefore, err := st.GetThankYouBoard(ctx, api.ThankYouQuery{
		Scope:            api.ThankYouScopeCreator,
		CreatorAccountID: "creator-ty",
		Period:           api.ThankYouPeriodAllTime,
	})
	if err != nil || len(creatorAllBefore) != 1 || creatorAllBefore[0].TotalCents != 1000 {
		t.Fatalf("expected creator all_time Thank-You entry=1000 before refund, got %+v err=%v", creatorAllBefore, err)
	}
	workAllBefore, err := st.GetThankYouBoard(ctx, api.ThankYouQuery{
		Scope:    api.ThankYouScopeWork,
		WorkKind: "video",
		WorkID:   "vid-ty-1",
		Period:   api.ThankYouPeriodAllTime,
	})
	if err != nil || len(workAllBefore) != 1 || workAllBefore[0].TotalCents != 1000 {
		t.Fatalf("expected work all_time Thank-You entry=1000 before refund, got %+v err=%v", workAllBefore, err)
	}

	// 3. Refund the settled charge -> MUST decrement BOTH monthly AND all_time Thank-You leaderboards to empty!
	refundOut, err := st.ProcessPaymentCallback(ctx, billing.CallbackVerification{
		Provider:        "flaky-test",
		EventID:         "evt-refund-1",
		ProviderTxID:    "ptx-1-ref",
		OrderID:         cbOut.Charge.OrderID,
		Status:          "refunded",
		AmountCents:     1000,
		Currency:        "CNY",
		SettledAtMillis: now + 2000,
	}, now+2000)
	if err != nil || refundOut.Status != api.OrderStatusRefunded {
		t.Fatalf("ProcessPaymentCallback(refund) failed: %+v err=%v", refundOut, err)
	}

	creatorAllAfter, err := st.GetThankYouBoard(ctx, api.ThankYouQuery{
		Scope:            api.ThankYouScopeCreator,
		CreatorAccountID: "creator-ty",
		Period:           api.ThankYouPeriodAllTime,
	})
	if err != nil || len(creatorAllAfter) != 0 {
		t.Fatalf("expected creator all_time Thank-You board empty after refund, got %+v err=%v", creatorAllAfter, err)
	}
	workAllAfter, err := st.GetThankYouBoard(ctx, api.ThankYouQuery{
		Scope:    api.ThankYouScopeWork,
		WorkKind: "video",
		WorkID:   "vid-ty-1",
		Period:   api.ThankYouPeriodAllTime,
	})
	if err != nil || len(workAllAfter) != 0 {
		t.Fatalf("expected work all_time Thank-You board empty after refund, got %+v err=%v", workAllAfter, err)
	}
}
