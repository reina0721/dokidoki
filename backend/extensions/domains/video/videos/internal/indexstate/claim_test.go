package indexstate_test

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
	"testing"
	"time"
)

type claimLedger struct {
	indexworker.Ledger
	fenced int64
	seen   indexstate.Claim
}

func (s *claimLedger) Fence(_ context.Context, id int64) error { s.fenced = id; return nil }
func (s *claimLedger) Owns(_ context.Context, c indexstate.Claim) (bool, error) {
	s.seen = c
	return false, nil
}

type restore func(context.Context, int64, func(context.Context) error) error

func (r restore) RestoreIndex(c context.Context, id int64, f func(context.Context) error) error {
	return r(c, id, f)
}
func TestExpiredClaimPreservesItsGenerationAndToken(t *testing.T) {
	claim := indexstate.Claim{ID: 12, Generation: 9, Token: "retired", Attempts: 3}
	ledger := new(claimLedger)
	r := restore(func(ctx context.Context, id int64, fence func(context.Context) error) error {
		if id != claim.ID {
			t.Fatalf("wrong video %d", id)
		}
		err := fence(ctx)
		if err != indexworker.ErrClaimLost {
			t.Fatalf("lost claim allowed publication: %v", err)
		}
		return err
	})
	if err := indexworker.RunClaim(t.Context(), time.Second, ledger, r, claim); err != nil || ledger.fenced != claim.ID || ledger.seen != claim {
		t.Fatalf("stale generation %+v: %v", ledger, err)
	}
}
