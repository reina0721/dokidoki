package store

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

func TestEscrowValidationAndPayoutConservation(t *testing.T) {
	if !api.ValidCoinReason(api.CoinReasonVIPMonthlyGrant) {
		t.Fatal("expected CoinReasonVIPMonthlyGrant to be a valid coin reason")
	}
	if api.ValidSpendReason(api.CoinReasonVIPMonthlyGrant) {
		t.Fatal("CoinReasonVIPMonthlyGrant must not be allowed as a self-service spend reason")
	}

	// validateEscrowHoldInput edge cases.
	if _, err := validateEscrowHoldInput(api.EscrowHoldInput{
		PayerAccountID: "   ",
		Amount:         10,
		Reason:         api.CoinReasonBounty,
	}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("empty payer: got %v, want ErrInvalidInput", err)
	}
	if _, err := validateEscrowHoldInput(api.EscrowHoldInput{
		EscrowID:       strings.Repeat("x", maxEscrowKeyRunes+1),
		PayerAccountID: "u1",
		Amount:         10,
		Reason:         api.CoinReasonBounty,
	}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("oversized escrowId: got %v, want ErrInvalidInput", err)
	}
	for _, amt := range []int64{0, -1, -500} {
		if _, err := validateEscrowHoldInput(api.EscrowHoldInput{
			PayerAccountID: "u1",
			Amount:         amt,
			Reason:         api.CoinReasonBounty,
		}); !errors.Is(err, api.ErrInvalidCoinAmount) {
			t.Fatalf("amount=%d: got %v, want ErrInvalidCoinAmount", amt, err)
		}
	}
	if _, err := validateEscrowHoldInput(api.EscrowHoldInput{
		PayerAccountID: "u1",
		Amount:         10,
		Reason:         "unknown_reason",
	}); !errors.Is(err, api.ErrInvalidCoinReason) {
		t.Fatalf("invalid reason: got %v, want ErrInvalidCoinReason", err)
	}
	if _, err := validateEscrowHoldInput(api.EscrowHoldInput{
		PayerAccountID: "u1",
		Amount:         10,
		Reason:         api.CoinReasonBounty,
		IdempotencyKey: strings.Repeat("k", maxEscrowKeyRunes+1),
	}); !errors.Is(err, api.ErrInvalidIdempotencyKey) {
		t.Fatalf("oversized idempotency key: got %v, want ErrInvalidIdempotencyKey", err)
	}
	vh, err := validateEscrowHoldInput(api.EscrowHoldInput{
		EscrowID:       " esc-1 ",
		PayerAccountID: " payer-1 ",
		Amount:         42,
		Reason:         " VIP_MONTHLY_GRANT ",
		RefKind:        " bounty ",
		RefID:          " b-1 ",
		IdempotencyKey: " hold-1 ",
		Now:            12345,
	})
	if err != nil {
		t.Fatalf("expected valid hold input, got %v", err)
	}
	if vh.escrowID != "esc-1" || vh.payerAccountID != "payer-1" || vh.reason != api.CoinReasonVIPMonthlyGrant || vh.idemKey != "hold-1" {
		t.Fatalf("unexpected normalized hold input: %+v", vh)
	}

	// normalizeEscrowPayouts: invalid cases, duplicate merging, deterministic sort, overflow guard.
	if _, _, err := normalizeEscrowPayouts(nil); !errors.Is(err, api.ErrInvalidEscrowPayouts) {
		t.Fatalf("empty payouts: got %v, want ErrInvalidEscrowPayouts", err)
	}
	if _, _, err := normalizeEscrowPayouts([]api.EscrowPayout{{RecipientAccountID: " ", Amount: 10}}); !errors.Is(err, api.ErrInvalidEscrowPayouts) {
		t.Fatalf("empty recipient: got %v, want ErrInvalidEscrowPayouts", err)
	}
	if _, _, err := normalizeEscrowPayouts([]api.EscrowPayout{{RecipientAccountID: "u1", Amount: 0}}); !errors.Is(err, api.ErrInvalidEscrowPayouts) {
		t.Fatalf("zero payout: got %v, want ErrInvalidEscrowPayouts", err)
	}
	if _, _, err := normalizeEscrowPayouts([]api.EscrowPayout{{RecipientAccountID: "u1", Amount: -5}}); !errors.Is(err, api.ErrInvalidEscrowPayouts) {
		t.Fatalf("negative payout: got %v, want ErrInvalidEscrowPayouts", err)
	}
	if _, _, err := normalizeEscrowPayouts([]api.EscrowPayout{
		{RecipientAccountID: "u1", Amount: math.MaxInt64},
		{RecipientAccountID: "u2", Amount: 1},
	}); !errors.Is(err, api.ErrInvalidEscrowPayouts) {
		t.Fatalf("overflow total payout: got %v, want ErrInvalidEscrowPayouts", err)
	}
	if _, _, err := normalizeEscrowPayouts([]api.EscrowPayout{
		{RecipientAccountID: "u1", Amount: math.MaxInt64},
		{RecipientAccountID: "u1", Amount: 1},
	}); !errors.Is(err, api.ErrInvalidEscrowPayouts) {
		t.Fatalf("overflow duplicate recipient: got %v, want ErrInvalidEscrowPayouts", err)
	}

	merged, total, err := normalizeEscrowPayouts([]api.EscrowPayout{
		{RecipientAccountID: "u-b", Amount: 15},
		{RecipientAccountID: " u-a ", Amount: 25},
		{RecipientAccountID: "u-b", Amount: 10},
	})
	if err != nil {
		t.Fatalf("merge payouts failed: %v", err)
	}
	if total != 50 || len(merged) != 2 || merged[0].RecipientAccountID != "u-a" || merged[0].Amount != 25 || merged[1].RecipientAccountID != "u-b" || merged[1].Amount != 25 {
		t.Fatalf("unexpected merged payouts: total=%d merged=%+v", total, merged)
	}

	// Conservation checks.
	if err := checkEscrowConservation(50, 50); err != nil {
		t.Fatalf("exact conservation failed: %v", err)
	}
	for _, tc := range [][2]int64{{50, 49}, {50, 51}, {0, 0}, {-10, -10}} {
		if err := checkEscrowConservation(tc[0], tc[1]); !errors.Is(err, api.ErrInvalidEscrowPayouts) {
			t.Fatalf("conservation(%d,%d): got %v, want ErrInvalidEscrowPayouts", tc[0], tc[1], err)
		}
	}

	// Settle & Refund validation.
	if _, err := validateEscrowSettleInput(api.EscrowSettleInput{
		EscrowID: "",
		Payouts:  []api.EscrowPayout{{RecipientAccountID: "u1", Amount: 10}},
	}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("settle empty escrowId: got %v, want ErrInvalidInput", err)
	}
	if _, err := validateEscrowSettleInput(api.EscrowSettleInput{
		EscrowID:       "e1",
		Payouts:        []api.EscrowPayout{{RecipientAccountID: "u1", Amount: 10}},
		IdempotencyKey: strings.Repeat("s", maxEscrowKeyRunes+1),
	}); !errors.Is(err, api.ErrInvalidIdempotencyKey) {
		t.Fatalf("settle oversized idem key: got %v, want ErrInvalidIdempotencyKey", err)
	}
	if _, err := validateEscrowRefundInput(api.EscrowRefundInput{EscrowID: "  "}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("refund empty escrowId: got %v, want ErrInvalidInput", err)
	}
	if _, err := validateEscrowRefundInput(api.EscrowRefundInput{
		EscrowID:       "e1",
		IdempotencyKey: strings.Repeat("r", maxEscrowKeyRunes+1),
	}); !errors.Is(err, api.ErrInvalidIdempotencyKey) {
		t.Fatalf("refund oversized idem key: got %v, want ErrInvalidIdempotencyKey", err)
	}

	// Journal idempotency keys stay bounded and collision-free.
	longID := strings.Repeat("a", 120)
	longRecip := strings.Repeat("b", 120)
	kHold := escrowJournalIdempotencyKey("hold", longID, "")
	kSettle1 := escrowJournalIdempotencyKey("settle", longID, longRecip)
	kSettle2 := escrowJournalIdempotencyKey("settle", longID, longRecip+"c")
	kRefund := escrowJournalIdempotencyKey("refund", longID, "")
	for _, k := range []string{kHold, kSettle1, kSettle2, kRefund} {
		if utf8.RuneCountInString(k) > maxEscrowKeyRunes {
			t.Fatalf("journal idempotency key exceeded %d runes: %q", maxEscrowKeyRunes, k)
		}
	}
	if kHold == kRefund || kSettle1 == kSettle2 || kHold == kSettle1 {
		t.Fatalf("expected distinct journal keys, got hold=%q settle1=%q settle2=%q refund=%q", kHold, kSettle1, kSettle2, kRefund)
	}
	if got := escrowCounterpartyAccount("esc-42"); got != "system:escrow:esc-42" {
		t.Fatalf("counterparty = %q, want system:escrow:esc-42", got)
	}

	// Nil-DB store fails fast on validation before hitting storage, and returns ErrStorageUnavailable on valid inputs.
	nilStore, err := New(nil, Dependencies{})
	if err != nil {
		t.Fatalf("New nil store failed: %v", err)
	}
	if _, err := nilStore.Hold(t.Context(), api.EscrowHoldInput{PayerAccountID: "u1", Amount: 0, Reason: api.CoinReasonBounty}); !errors.Is(err, api.ErrInvalidCoinAmount) {
		t.Fatalf("nilStore.Hold invalid amount: got %v, want ErrInvalidCoinAmount", err)
	}
	if _, err := nilStore.Hold(t.Context(), api.EscrowHoldInput{PayerAccountID: "u1", Amount: 10, Reason: api.CoinReasonBounty}); !errors.Is(err, api.ErrStorageUnavailable) {
		t.Fatalf("nilStore.Hold valid input: got %v, want ErrStorageUnavailable", err)
	}
	if _, err := nilStore.Settle(t.Context(), api.EscrowSettleInput{EscrowID: "e1"}); !errors.Is(err, api.ErrInvalidEscrowPayouts) {
		t.Fatalf("nilStore.Settle empty payouts: got %v, want ErrInvalidEscrowPayouts", err)
	}
	if _, err := nilStore.Settle(t.Context(), api.EscrowSettleInput{
		EscrowID: "e1",
		Payouts:  []api.EscrowPayout{{RecipientAccountID: "u2", Amount: 10}},
	}); !errors.Is(err, api.ErrStorageUnavailable) {
		t.Fatalf("nilStore.Settle valid input: got %v, want ErrStorageUnavailable", err)
	}
	if _, err := nilStore.Refund(t.Context(), api.EscrowRefundInput{EscrowID: ""}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("nilStore.Refund empty id: got %v, want ErrInvalidInput", err)
	}
	if _, err := nilStore.Refund(t.Context(), api.EscrowRefundInput{EscrowID: "e1"}); !errors.Is(err, api.ErrStorageUnavailable) {
		t.Fatalf("nilStore.Refund valid input: got %v, want ErrStorageUnavailable", err)
	}
	if _, _, err := nilStore.GetEscrow(t.Context(), ""); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("nilStore.GetEscrow empty id: got %v, want ErrInvalidInput", err)
	}
	if _, _, err := nilStore.GetEscrow(t.Context(), "e1"); !errors.Is(err, api.ErrStorageUnavailable) {
		t.Fatalf("nilStore.GetEscrow valid id: got %v, want ErrStorageUnavailable", err)
	}
}

func TestMongoStoreEscrowHoldSettleConservationAndIdempotency(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC).UnixMilli()

	// Seed payer with 100 coins via CoinReasonVIPMonthlyGrant.
	cred, err := st.Credit(ctx, api.CoinTransferInput{
		AccountID:      "payer-1",
		Amount:         100,
		Reason:         api.CoinReasonVIPMonthlyGrant,
		RefKind:        "vip_cycle",
		RefID:          "2026-12",
		IdempotencyKey: "vip-grant-2026-12-payer-1",
		Now:            now,
	})
	if err != nil || cred.BalanceAfter != 100 {
		t.Fatalf("seed credit failed: %+v err=%v", cred, err)
	}
	_, vipRows, vipTotal, err := st.ListCoinLedger(ctx, api.CoinLedgerQuery{
		AccountID: "payer-1",
		Reason:    api.CoinReasonVIPMonthlyGrant,
		Page:      1,
		PageSize:  10,
	})
	if err != nil || vipTotal != 1 || len(vipRows) != 1 || vipRows[0].Reason != api.CoinReasonVIPMonthlyGrant {
		t.Fatalf("ListCoinLedger vip_monthly_grant failed: total=%d rows=%+v err=%v", vipTotal, vipRows, err)
	}

	// Nonexistent escrow lookups and mutations.
	if _, found, err := st.GetEscrow(ctx, "missing-escrow"); err != nil || found {
		t.Fatalf("GetEscrow missing: found=%v err=%v", found, err)
	}
	if _, err := st.Settle(ctx, api.EscrowSettleInput{
		EscrowID: "missing-escrow",
		Payouts:  []api.EscrowPayout{{RecipientAccountID: "w1", Amount: 10}},
		Now:      now + 100,
	}); !errors.Is(err, api.ErrEscrowNotFound) {
		t.Fatalf("Settle missing: got %v, want ErrEscrowNotFound", err)
	}
	if _, err := st.Refund(ctx, api.EscrowRefundInput{
		EscrowID: "missing-escrow",
		Now:      now + 100,
	}); !errors.Is(err, api.ErrEscrowNotFound) {
		t.Fatalf("Refund missing: got %v, want ErrEscrowNotFound", err)
	}

	// Overdraft hold rejected cleanly without creating escrow or mutating balance.
	if _, err := st.Hold(ctx, api.EscrowHoldInput{
		EscrowID:       "esc-overdraft",
		PayerAccountID: "payer-1",
		Amount:         101,
		Reason:         api.CoinReasonBounty,
		IdempotencyKey: "hold-overdraft",
		Now:            now + 200,
	}); !errors.Is(err, api.ErrInsufficientCoins) {
		t.Fatalf("overdraft hold: got %v, want ErrInsufficientCoins", err)
	}
	if _, found, err := st.GetEscrow(ctx, "esc-overdraft"); err != nil || found {
		t.Fatalf("overdraft hold must not persist escrow: found=%v err=%v", found, err)
	}

	// Hold 60 coins for a bounty.
	held, err := st.Hold(ctx, api.EscrowHoldInput{
		EscrowID:       "esc-bounty-1",
		PayerAccountID: "payer-1",
		Amount:         60,
		Reason:         api.CoinReasonBounty,
		RefKind:        "bounty",
		RefID:          "b-100",
		IdempotencyKey: "hold-bounty-1",
		Now:            now + 1000,
	})
	if err != nil {
		t.Fatalf("Hold failed: %v", err)
	}
	if held.EscrowID != "esc-bounty-1" || held.PayerAccountID != "payer-1" || held.Amount != 60 || held.Status != api.EscrowStatusHeld || held.Idempotent || held.CreatedAt != now+1000 || held.SettledAt != 0 {
		t.Fatalf("unexpected held record: %+v", held)
	}

	// Idempotent replay by holdIdempotencyKey and by escrowId must not debit again.
	heldReplayKey, err := st.Hold(ctx, api.EscrowHoldInput{
		RefKind: "bounty", RefID: "b-100",
		EscrowID:       "esc-bounty-1",
		PayerAccountID: "payer-1",
		Amount:         60,
		Reason:         api.CoinReasonBounty,
		IdempotencyKey: "hold-bounty-1",
		Now:            now + 1500,
	})
	if err != nil || !heldReplayKey.Idempotent || heldReplayKey.EscrowID != "esc-bounty-1" {
		t.Fatalf("expected idempotent hold replay by key: %+v err=%v", heldReplayKey, err)
	}
	heldReplayID, err := st.Hold(ctx, api.EscrowHoldInput{
		RefKind: "bounty", RefID: "b-100",
		EscrowID:       "esc-bounty-1",
		PayerAccountID: "payer-1",
		Amount:         60,
		Reason:         api.CoinReasonBounty,
		Now:            now + 1600,
	})
	if err != nil || !heldReplayID.Idempotent || heldReplayID.EscrowID != "esc-bounty-1" {
		t.Fatalf("expected idempotent hold replay by escrowId: %+v err=%v", heldReplayID, err)
	}

	// Verify payer balance and debit journal counterparty "system:escrow:esc-bounty-1".
	payerBal, payerJournal, _, err := st.ListCoinLedger(ctx, api.CoinLedgerQuery{AccountID: "payer-1", Page: 1, PageSize: 10})
	if err != nil || payerBal.Balance != 40 || payerBal.TotalDebited != 60 || len(payerJournal) != 2 {
		t.Fatalf("unexpected payer ledger after hold: bal=%+v journal=%+v err=%v", payerBal, payerJournal, err)
	}
	if payerJournal[0].Direction != api.CoinDirectionDebit || payerJournal[0].DebitAccount != "payer-1" || payerJournal[0].CreditAccount != "system:escrow:esc-bounty-1" || payerJournal[0].Amount != 60 {
		t.Fatalf("unexpected hold debit journal entry: %+v", payerJournal[0])
	}

	// Conservation checks: sum < 60 and sum > 60 must be rejected, leaving escrow held.
	for _, bad := range [][]api.EscrowPayout{
		{{RecipientAccountID: "winner-1", Amount: 59}},
		{{RecipientAccountID: "winner-1", Amount: 40}, {RecipientAccountID: "winner-2", Amount: 21}},
	} {
		if _, err := st.Settle(ctx, api.EscrowSettleInput{
			EscrowID:       "esc-bounty-1",
			Payouts:        bad,
			IdempotencyKey: "bad-settle",
			Now:            now + 2000,
		}); !errors.Is(err, api.ErrInvalidEscrowPayouts) {
			t.Fatalf("non-conserving payouts %+v: got %v, want ErrInvalidEscrowPayouts", bad, err)
		}
	}
	stillHeld, found, err := st.GetEscrow(ctx, "esc-bounty-1")
	if err != nil || !found || stillHeld.Status != api.EscrowStatusHeld {
		t.Fatalf("escrow must remain held after rejected settle: %+v found=%v err=%v", stillHeld, found, err)
	}

	// Settle with duplicate recipient merged safely (winner-1: 25, winner-2: 15+20=35 -> sum 60).
	settled, err := st.Settle(ctx, api.EscrowSettleInput{
		EscrowID: "esc-bounty-1",
		Payouts: []api.EscrowPayout{
			{RecipientAccountID: "winner-2", Amount: 15},
			{RecipientAccountID: "winner-1", Amount: 25},
			{RecipientAccountID: "winner-2", Amount: 20},
		},
		IdempotencyKey: "settle-bounty-1",
		Now:            now + 3000,
	})
	if err != nil {
		t.Fatalf("Settle failed: %v", err)
	}
	if settled.Status != api.EscrowStatusSettled || settled.Idempotent || settled.SettledAt != now+3000 {
		t.Fatalf("unexpected settled record: %+v", settled)
	}

	for _, bad := range [][]api.EscrowPayout{
		{{RecipientAccountID: "winner-3", Amount: 60}},
		{{RecipientAccountID: "winner-1", Amount: 35}, {RecipientAccountID: "winner-2", Amount: 25}},
	} {
		if _, err := st.Settle(ctx, api.EscrowSettleInput{
			EscrowID: held.EscrowID, IdempotencyKey: "settle-bounty-1", Payouts: bad,
		}); !errors.Is(err, api.ErrInvalidIdempotencyKey) {
			t.Errorf("changed payout replay: got %v, want ErrInvalidIdempotencyKey", err)
		}
	}
	if _, err := st.Hold(ctx, api.EscrowHoldInput{
		EscrowID: held.EscrowID, IdempotencyKey: "hold-bounty-1", PayerAccountID: "other", Amount: 60,
		Reason: api.CoinReasonBounty, RefKind: "bounty", RefID: "b-100",
	}); !errors.Is(err, api.ErrInvalidIdempotencyKey) {
		t.Errorf("changed payer replay: got %v, want ErrInvalidIdempotencyKey", err)
	}

	page, err := st.ListEscrows(ctx, api.CoinReasonBounty, "bounty", "", now+2000, 1)
	if err != nil || len(page) != 1 || page[0].SettleIdempotencyKey != "settle-bounty-1" || len(page[0].Payouts) != 2 ||
		page[0].Payouts[0].RecipientAccountID != "winner-1" || page[0].Payouts[0].Amount != 25 || page[0].Payouts[1].Amount != 35 {
		t.Fatalf("ledger audit page: %+v err=%v", page, err)
	}
	tail, err := st.ListEscrows(ctx, api.CoinReasonBounty, "bounty", page[0].EscrowID, now+2000, 1)
	if err != nil || len(tail) != 0 {
		t.Fatalf("replayed cursor: %+v err=%v", tail, err)
	}

	// Verify recipient balances and double-entry credit journal rows.
	w1Bal, w1Journal, _, err := st.ListCoinLedger(ctx, api.CoinLedgerQuery{AccountID: "winner-1", Page: 1, PageSize: 10})
	if err != nil || w1Bal.Balance != 25 || len(w1Journal) != 1 || w1Journal[0].DebitAccount != "system:escrow:esc-bounty-1" || w1Journal[0].CreditAccount != "winner-1" || w1Journal[0].Direction != api.CoinDirectionCredit {
		t.Fatalf("unexpected winner-1 ledger: bal=%+v journal=%+v err=%v", w1Bal, w1Journal, err)
	}
	w2Bal, w2Journal, _, err := st.ListCoinLedger(ctx, api.CoinLedgerQuery{AccountID: "winner-2", Page: 1, PageSize: 10})
	if err != nil || w2Bal.Balance != 35 || len(w2Journal) != 1 || w2Journal[0].DebitAccount != "system:escrow:esc-bounty-1" || w2Journal[0].CreditAccount != "winner-2" || w2Journal[0].Amount != 35 {
		t.Fatalf("unexpected winner-2 ledger: bal=%+v journal=%+v err=%v", w2Bal, w2Journal, err)
	}
	if w1Journal[0].TxID == "" || w1Journal[0].TxID != w2Journal[0].TxID {
		t.Fatalf("expected settlement journal entries to share txId: w1=%q w2=%q", w1Journal[0].TxID, w2Journal[0].TxID)
	}

	// Idempotent Settle replay with same settleIdempotencyKey succeeds without double credit.
	settledReplay, err := st.Settle(ctx, api.EscrowSettleInput{
		EscrowID:       "esc-bounty-1",
		Payouts:        []api.EscrowPayout{{RecipientAccountID: "winner-1", Amount: 25}, {RecipientAccountID: "winner-2", Amount: 35}},
		IdempotencyKey: "settle-bounty-1",
		Now:            now + 4000,
	})
	if err != nil || !settledReplay.Idempotent || settledReplay.Status != api.EscrowStatusSettled {
		t.Fatalf("expected idempotent settle replay: %+v err=%v", settledReplay, err)
	}
	w1After, _ := st.GetBalance(ctx, "winner-1")
	w2After, _ := st.GetBalance(ctx, "winner-2")
	if w1After.Balance != 25 || w2After.Balance != 35 {
		t.Fatalf("idempotent settle replay altered balances: w1=%d w2=%d", w1After.Balance, w2After.Balance)
	}

	// Double settle with different or empty key, and refund on settled escrow, must all fail with ErrEscrowAlreadySettled.
	if _, err := st.Settle(ctx, api.EscrowSettleInput{
		EscrowID:       "esc-bounty-1",
		Payouts:        []api.EscrowPayout{{RecipientAccountID: "winner-1", Amount: 60}},
		IdempotencyKey: "settle-bounty-1-second",
		Now:            now + 4100,
	}); !errors.Is(err, api.ErrEscrowAlreadySettled) {
		t.Fatalf("double settle (new key): got %v, want ErrEscrowAlreadySettled", err)
	}
	if _, err := st.Settle(ctx, api.EscrowSettleInput{
		EscrowID: "esc-bounty-1",
		Payouts:  []api.EscrowPayout{{RecipientAccountID: "winner-1", Amount: 60}},
		Now:      now + 4200,
	}); !errors.Is(err, api.ErrEscrowAlreadySettled) {
		t.Fatalf("double settle (empty key): got %v, want ErrEscrowAlreadySettled", err)
	}
	if _, err := st.Refund(ctx, api.EscrowRefundInput{
		EscrowID:       "esc-bounty-1",
		IdempotencyKey: "refund-after-settle",
		Now:            now + 4300,
	}); !errors.Is(err, api.ErrEscrowAlreadySettled) {
		t.Fatalf("refund after settle: got %v, want ErrEscrowAlreadySettled", err)
	}
	if _, err := st.Refund(ctx, api.EscrowRefundInput{
		EscrowID:       "esc-bounty-1",
		IdempotencyKey: "settle-bounty-1",
		Now:            now + 4400,
	}); !errors.Is(err, api.ErrEscrowAlreadySettled) {
		t.Fatalf("refund reusing settle key: got %v, want ErrEscrowAlreadySettled", err)
	}

	// Auto-generated EscrowID when omitted + cross-escrow settleIdempotencyKey rejection.
	autoHeld, err := st.Hold(ctx, api.EscrowHoldInput{
		PayerAccountID: "payer-1",
		Amount:         10,
		Reason:         api.CoinReasonContestReward,
		IdempotencyKey: "auto-hold-key",
		Now:            now + 5000,
	})
	if err != nil || autoHeld.EscrowID == "" || autoHeld.Idempotent {
		t.Fatalf("auto-id hold failed: %+v err=%v", autoHeld, err)
	}
	autoHeldReplay, err := st.Hold(ctx, api.EscrowHoldInput{
		PayerAccountID: "payer-1",
		Amount:         10,
		Reason:         api.CoinReasonContestReward,
		IdempotencyKey: "auto-hold-key",
		Now:            now + 5100,
	})
	if err != nil || !autoHeldReplay.Idempotent || autoHeldReplay.EscrowID != autoHeld.EscrowID {
		t.Fatalf("auto-id hold replay mismatch: %+v err=%v", autoHeldReplay, err)
	}
	if _, err := st.Settle(ctx, api.EscrowSettleInput{
		EscrowID:       autoHeld.EscrowID,
		Payouts:        []api.EscrowPayout{{RecipientAccountID: "winner-1", Amount: 10}},
		IdempotencyKey: "settle-bounty-1",
		Now:            now + 5200,
	}); !errors.Is(err, api.ErrInvalidIdempotencyKey) {
		t.Fatalf("cross-escrow settleIdempotencyKey reuse: got %v, want ErrInvalidIdempotencyKey", err)
	}
}

func TestMongoStoreEscrowRefundAndIdempotency(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	now := time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC).UnixMilli()

	if _, err := st.Credit(ctx, api.CoinTransferInput{
		AccountID:      "refund-payer",
		Amount:         50,
		Reason:         api.CoinReasonAdminGrant,
		IdempotencyKey: "refund-seed-50",
		Now:            now,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := st.Hold(ctx, api.EscrowHoldInput{
		EscrowID:       "esc-refund-1",
		PayerAccountID: "refund-payer",
		Amount:         30,
		Reason:         api.CoinReasonBounty,
		RefKind:        "bounty",
		RefID:          "b-refund",
		IdempotencyKey: "hold-refund-1",
		Now:            now + 1000,
	}); err != nil {
		t.Fatalf("Hold failed: %v", err)
	}
	balHeld, err := st.GetBalance(ctx, "refund-payer")
	if err != nil || balHeld.Balance != 20 {
		t.Fatalf("unexpected balance after hold: %+v err=%v", balHeld, err)
	}

	ref, err := st.Refund(ctx, api.EscrowRefundInput{
		EscrowID:       "esc-refund-1",
		IdempotencyKey: "refund-key-1",
		Now:            now + 2000,
	})
	if err != nil || ref.Status != api.EscrowStatusRefunded || ref.Idempotent || ref.SettledAt != now+2000 {
		t.Fatalf("unexpected refund outcome: %+v err=%v", ref, err)
	}

	// Payer balance restored to 50 and double-entry credit journal appended.
	balAfter, journal, _, err := st.ListCoinLedger(ctx, api.CoinLedgerQuery{AccountID: "refund-payer", Page: 1, PageSize: 10})
	if err != nil || balAfter.Balance != 50 || balAfter.TotalCredited != 80 || balAfter.TotalDebited != 30 || len(journal) != 3 {
		t.Fatalf("unexpected ledger after refund: bal=%+v journal=%+v err=%v", balAfter, journal, err)
	}
	if journal[0].Direction != api.CoinDirectionCredit || journal[0].DebitAccount != "system:escrow:esc-refund-1" || journal[0].CreditAccount != "refund-payer" || journal[0].Amount != 30 || journal[0].BalanceAfter != 50 {
		t.Fatalf("unexpected refund credit journal row: %+v", journal[0])
	}

	// Idempotent refund replay returns Idempotent=true without double crediting.
	refReplay, err := st.Refund(ctx, api.EscrowRefundInput{
		EscrowID:       "esc-refund-1",
		IdempotencyKey: "refund-key-1",
		Now:            now + 2500,
	})
	if err != nil || !refReplay.Idempotent || refReplay.Status != api.EscrowStatusRefunded {
		t.Fatalf("expected idempotent refund replay: %+v err=%v", refReplay, err)
	}
	balReplay, _ := st.GetBalance(ctx, "refund-payer")
	if balReplay.Balance != 50 {
		t.Fatalf("idempotent refund replay altered balance: %+v", balReplay)
	}

	// Second refund with different or empty key, and settle after refund, must fail with ErrEscrowAlreadySettled.
	if _, err := st.Refund(ctx, api.EscrowRefundInput{
		EscrowID:       "esc-refund-1",
		IdempotencyKey: "refund-key-2",
		Now:            now + 3000,
	}); !errors.Is(err, api.ErrEscrowAlreadySettled) {
		t.Fatalf("double refund (new key): got %v, want ErrEscrowAlreadySettled", err)
	}
	if _, err := st.Refund(ctx, api.EscrowRefundInput{
		EscrowID: "esc-refund-1",
		Now:      now + 3100,
	}); !errors.Is(err, api.ErrEscrowAlreadySettled) {
		t.Fatalf("double refund (empty key): got %v, want ErrEscrowAlreadySettled", err)
	}
	if _, err := st.Settle(ctx, api.EscrowSettleInput{
		EscrowID:       "esc-refund-1",
		Payouts:        []api.EscrowPayout{{RecipientAccountID: "winner-x", Amount: 30}},
		IdempotencyKey: "refund-key-1",
		Now:            now + 3200,
	}); !errors.Is(err, api.ErrEscrowAlreadySettled) {
		t.Fatalf("settle after refund: got %v, want ErrEscrowAlreadySettled", err)
	}

	got, found, err := st.GetEscrow(ctx, "esc-refund-1")
	if err != nil || !found || got.Status != api.EscrowStatusRefunded || got.SettledAt != now+2000 {
		t.Fatalf("GetEscrow after refund: %+v found=%v err=%v", got, found, err)
	}
}

func TestMongoStoreEscrowConcurrencyOverdraftAndDoubleSettle(t *testing.T) {
	ctx, _, st := newTestStore(t, Dependencies{})
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC).UnixMilli()

	// 1. Concurrent Hold overdraft guard: balance=10, 8 goroutines x 4 coins -> strictly 2 succeed, 6 rejected.
	if _, err := st.Credit(ctx, api.CoinTransferInput{
		AccountID:      "race-payer",
		Amount:         10,
		Reason:         api.CoinReasonAdminGrant,
		IdempotencyKey: "race-escrow-seed-10",
		Now:            now,
	}); err != nil {
		t.Fatal(err)
	}
	var holdOK, holdInsuff atomic.Int64
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := st.Hold(ctx, api.EscrowHoldInput{
				EscrowID:       fmt.Sprintf("race-hold-%d", idx),
				PayerAccountID: "race-payer",
				Amount:         4,
				Reason:         api.CoinReasonBounty,
				IdempotencyKey: fmt.Sprintf("race-hold-key-%d", idx),
				Now:            now + 100 + int64(idx),
			})
			switch {
			case err == nil:
				holdOK.Add(1)
			case errors.Is(err, api.ErrInsufficientCoins):
				holdInsuff.Add(1)
			default:
				t.Errorf("unexpected concurrent hold error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if holdOK.Load() != 2 || holdInsuff.Load() != 6 {
		t.Fatalf("concurrent escrow hold overdraft invariant broken: ok=%d insufficient=%d", holdOK.Load(), holdInsuff.Load())
	}
	balRace, err := st.GetBalance(ctx, "race-payer")
	if err != nil || balRace.Balance != 2 {
		t.Fatalf("unexpected race-payer balance: %+v err=%v", balRace, err)
	}

	// 2. Concurrent idempotent Hold retries + Settle vs Refund race with strict coin conservation.
	if _, err := st.Credit(ctx, api.CoinTransferInput{
		AccountID:      "settle-race-payer",
		Amount:         100,
		Reason:         api.CoinReasonVIPMonthlyGrant,
		IdempotencyKey: "settle-race-seed-100",
		Now:            now + 500,
	}); err != nil {
		t.Fatal(err)
	}
	var freshHold, idemHold atomic.Int64
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec, err := st.Hold(ctx, api.EscrowHoldInput{
				EscrowID:       "esc-race-shared",
				PayerAccountID: "settle-race-payer",
				Amount:         40,
				Reason:         api.CoinReasonBounty,
				IdempotencyKey: "esc-race-shared-hold-key",
				Now:            now + 1000,
			})
			if err != nil {
				t.Errorf("concurrent idempotent hold failed: %v", err)
				return
			}
			if rec.Idempotent {
				idemHold.Add(1)
			} else {
				freshHold.Add(1)
			}
		}()
	}
	wg.Wait()
	if freshHold.Load() != 1 || idemHold.Load() != 5 {
		t.Fatalf("expected 1 fresh + 5 idempotent holds, got fresh=%d idem=%d", freshHold.Load(), idemHold.Load())
	}
	balAfterSharedHold, err := st.GetBalance(ctx, "settle-race-payer")
	if err != nil || balAfterSharedHold.Balance != 60 {
		t.Fatalf("expected balance 60 after shared hold, got %+v err=%v", balAfterSharedHold, err)
	}

	// Fire 4 concurrent Settles (distinct recipients & keys) + 4 concurrent Refunds (distinct keys).
	var winners, alreadySettled atomic.Int64
	for i := range 4 {
		wg.Add(2)
		go func(idx int) {
			defer wg.Done()
			_, err := st.Settle(ctx, api.EscrowSettleInput{
				EscrowID:       "esc-race-shared",
				Payouts:        []api.EscrowPayout{{RecipientAccountID: fmt.Sprintf("race-recipient-%d", idx), Amount: 40}},
				IdempotencyKey: fmt.Sprintf("race-settle-%d", idx),
				Now:            now + 2000 + int64(idx),
			})
			switch {
			case err == nil:
				winners.Add(1)
			case errors.Is(err, api.ErrEscrowAlreadySettled):
				alreadySettled.Add(1)
			default:
				t.Errorf("unexpected concurrent settle error: %v", err)
			}
		}(i)
		go func(idx int) {
			defer wg.Done()
			_, err := st.Refund(ctx, api.EscrowRefundInput{
				EscrowID:       "esc-race-shared",
				IdempotencyKey: fmt.Sprintf("race-refund-%d", idx),
				Now:            now + 2100 + int64(idx),
			})
			switch {
			case err == nil:
				winners.Add(1)
			case errors.Is(err, api.ErrEscrowAlreadySettled):
				alreadySettled.Add(1)
			default:
				t.Errorf("unexpected concurrent refund error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if winners.Load() != 1 || alreadySettled.Load() != 7 {
		t.Fatalf("double-settle/refund race invariant broken: winners=%d alreadySettled=%d", winners.Load(), alreadySettled.Load())
	}

	// Verify exact total coin conservation across payer + all 4 candidate recipients == 100!
	payerFinal, err := st.GetBalance(ctx, "settle-race-payer")
	if err != nil {
		t.Fatal(err)
	}
	totalSupply := payerFinal.Balance
	for i := range 4 {
		b, bErr := st.GetBalance(ctx, fmt.Sprintf("race-recipient-%d", i))
		if bErr != nil {
			t.Fatal(bErr)
		}
		totalSupply += b.Balance
	}
	if totalSupply != 100 {
		t.Fatalf("coin conservation violated after settle/refund race: totalSupply=%d, want 100", totalSupply)
	}
}
