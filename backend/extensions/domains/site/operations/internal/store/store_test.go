package store

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

type mockCoinLedger struct {
	credits []CoinTransferInput
}

func (m *mockCoinLedger) Credit(_ context.Context, in CoinTransferInput) (CoinTransferResult, error) {
	m.credits = append(m.credits, in)
	return CoinTransferResult{EntryID: "e-1", TxID: "tx-1", BalanceAfter: in.Amount}, nil
}

func (m *mockCoinLedger) Debit(_ context.Context, in CoinTransferInput) (CoinTransferResult, error) {
	return CoinTransferResult{EntryID: "e-2", TxID: "tx-2", BalanceAfter: 0}, nil
}

func (m *mockCoinLedger) GetBalance(_ context.Context, accountID string) (CoinBalance, error) {
	return CoinBalance{AccountID: accountID}, nil
}

func TestStoreConstructionAndPreparationMetadata(t *testing.T) {
	prep := Preparation()
	if prep.ID != "operations" || prep.Ensure == nil {
		t.Fatalf("unexpected preparation: %+v", prep)
	}
	if err := prep.Ensure(t.Context(), nil); err != nil {
		t.Fatalf("nil connection preparation should no-op cleanly: %v", err)
	}

	coins := &mockCoinLedger{}
	st := New(nil, nil, Dependencies{Coins: coins})
	var _ api.Store = st
	if _, err := st.ListEnabledPlacements(t.Context()); err != api.ErrStorageUnavailable {
		t.Fatalf("expected ErrStorageUnavailable with nil dbconn, got %v", err)
	}
	if _, err := st.PingDatabase(t.Context()); err != api.ErrStorageUnavailable {
		t.Fatalf("expected ErrStorageUnavailable on PingDatabase with nil dbconn, got %v", err)
	}
}
