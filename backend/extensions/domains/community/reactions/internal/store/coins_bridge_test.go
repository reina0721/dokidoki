package store

import (
	"context"
	"errors"
	"sync"
	"testing"
)

type stubUnifiedCoinLedger struct {
	mu      sync.Mutex
	balance map[string]int64
	credits []CoinTransferInput
	debits  []CoinTransferInput
	idem    map[string]bool
	failErr error
}

func (s *stubUnifiedCoinLedger) Credit(_ context.Context, in CoinTransferInput) (CoinTransferResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failErr != nil {
		return CoinTransferResult{}, s.failErr
	}
	if s.balance == nil {
		s.balance = map[string]int64{}
	}
	if s.idem == nil {
		s.idem = map[string]bool{}
	}
	if in.IdempotencyKey != "" && s.idem[in.IdempotencyKey] {
		return CoinTransferResult{EntryID: "dup", BalanceAfter: s.balance[in.AccountID], Idempotent: true}, nil
	}
	if in.IdempotencyKey != "" {
		s.idem[in.IdempotencyKey] = true
	}
	s.balance[in.AccountID] += in.Amount
	s.credits = append(s.credits, in)
	return CoinTransferResult{EntryID: "c-1", TxID: "tx-1", BalanceAfter: s.balance[in.AccountID]}, nil
}

func (s *stubUnifiedCoinLedger) Debit(_ context.Context, in CoinTransferInput) (CoinTransferResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failErr != nil {
		return CoinTransferResult{}, s.failErr
	}
	if s.balance == nil {
		s.balance = map[string]int64{}
	}
	if s.idem == nil {
		s.idem = map[string]bool{}
	}
	if in.IdempotencyKey != "" && s.idem[in.IdempotencyKey] {
		return CoinTransferResult{EntryID: "dup", BalanceAfter: s.balance[in.AccountID], Idempotent: true}, nil
	}
	if s.balance[in.AccountID] < in.Amount {
		return CoinTransferResult{}, errors.New("insufficient coins")
	}
	if in.IdempotencyKey != "" {
		s.idem[in.IdempotencyKey] = true
	}
	s.balance[in.AccountID] -= in.Amount
	s.debits = append(s.debits, in)
	return CoinTransferResult{EntryID: "d-1", TxID: "tx-2", BalanceAfter: s.balance[in.AccountID]}, nil
}

func (s *stubUnifiedCoinLedger) GetBalance(_ context.Context, accountID string) (CoinBalance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return CoinBalance{AccountID: accountID, Balance: s.balance[accountID]}, nil
}

func TestOptionalGrowthCoinLedgerMirrorBridge(t *testing.T) {
	// 1. Nil coin ledger is a clean no-op preserving standalone reactions behavior.
	standalone, err := New(nil, nil, Dependencies{})
	if err != nil {
		t.Fatalf("New standalone store failed: %v", err)
	}
	if err := standalone.mirrorCoinCredit(t.Context(), "u-1", "", 1, "daily_active", "daily_grant", "2026-12-07", "k1", 1000); err != nil {
		t.Fatalf("nil Coins credit should be no-op, got %v", err)
	}
	if err := standalone.mirrorCoinDebit(t.Context(), "u-1", "creator-1", 1, "tip", "video", "v-1", "k2", 2000); err != nil {
		t.Fatalf("nil Coins debit should be no-op, got %v", err)
	}

	// 2. Wired optional growth.coins@1 mirrors daily-grant, admin-grant, and tip cleanly.
	unified := &stubUnifiedCoinLedger{}
	wired, err := New(nil, nil, Dependencies{Coins: unified})
	if err != nil {
		t.Fatalf("New wired store failed: %v", err)
	}
	if err := wired.mirrorCoinCredit(t.Context(), "u-1", "", 1, "daily_active", "daily_grant", "2026-12-07", "reactions:daily_grant:u-1:2026-12-07", 1000); err != nil {
		t.Fatalf("daily_grant mirror failed: %v", err)
	}
	if err := wired.mirrorCoinCredit(t.Context(), "u-1", "admin-1", 5, "admin_grant", "admin_grant", "led-adm-1", "reactions:admin_grant:led-adm-1", 1500); err != nil {
		t.Fatalf("admin_grant mirror failed: %v", err)
	}
	if err := wired.mirrorCoinDebit(t.Context(), "u-1", "creator-1", 2, "tip", "video", "vid-42", "reactions:tip:led-tip-1", 2000); err != nil {
		t.Fatalf("tip mirror failed: %v", err)
	}
	bal, err := unified.GetBalance(t.Context(), "u-1")
	if err != nil || bal.Balance != 4 {
		t.Fatalf("expected mirrored unified balance 4, got %+v err=%v", bal, err)
	}
	if len(unified.credits) != 2 || unified.credits[0].Reason != "daily_active" || unified.credits[1].Reason != "admin_grant" {
		t.Fatalf("unexpected mirrored credits: %+v", unified.credits)
	}
	if len(unified.debits) != 1 || unified.debits[0].Reason != "tip" || unified.debits[0].Counterparty != "creator-1" || unified.debits[0].RefID != "vid-42" {
		t.Fatalf("unexpected mirrored debits: %+v", unified.debits)
	}
}
