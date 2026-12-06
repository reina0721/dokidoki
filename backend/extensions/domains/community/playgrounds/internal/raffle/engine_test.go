package raffle

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
)

func TestEvaluateVerifiableRandomAntiAltAndProofVerification(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	oldAccount := now - 30*24*int64(time.Hour/time.Millisecond)
	brandNewAlt := now - 2*24*int64(time.Hour/time.Millisecond)

	r := api.FloorRaffle{
		RaffleID:          "raf-100",
		DrawMode:          api.DrawModeVerifiableRandom,
		WinnerCount:       2,
		MinAccountAgeDays: 10,
		MinLevel:          2,
		DedupeByAccount:   true,
		PublicSeed:        "anniversary-2026-block-99",
	}

	candidates := []api.FloorCandidate{
		{Floor: 1, CommentID: "c1", AccountID: "acc-alt-new", UID: 501, AccountCreatedAt: brandNewAlt, UserLevel: 5},
		{Floor: 2, CommentID: "c2", AccountID: "acc-alt-lvl", UID: 502, AccountCreatedAt: oldAccount, UserLevel: 1},
		{Floor: 3, CommentID: "c3", AccountID: "acc-alice", UID: 101, AccountCreatedAt: oldAccount, UserLevel: 3},
		{Floor: 4, CommentID: "c4", AccountID: "acc-alice", UID: 101, AccountCreatedAt: oldAccount, UserLevel: 3}, // duplicate spam floor
		{Floor: 5, CommentID: "c5", AccountID: "acc-bob", UID: 102, AccountCreatedAt: oldAccount, UserLevel: 4},
		{Floor: 6, CommentID: "c6", AccountID: "acc-carol", UID: 103, AccountCreatedAt: oldAccount, UserLevel: 5},
		{Floor: 7, CommentID: "c7", AccountID: "acc-del", UID: 104, AccountCreatedAt: oldAccount, UserLevel: 5, Deleted: true},
	}

	out1, err := Evaluate(r, candidates, 7, 1, "acc-host", now)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if out1.FilteredAltCount != 2 {
		t.Fatalf("FilteredAltCount = %d, want 2", out1.FilteredAltCount)
	}
	if out1.EligibleCandidates != 3 {
		t.Fatalf("EligibleCandidates = %d, want 3 (alice deduped to floor 3 + bob + carol)", out1.EligibleCandidates)
	}
	if len(out1.Winners) != 2 {
		t.Fatalf("len(Winners) = %d, want 2", len(out1.Winners))
	}
	for _, w := range out1.Winners {
		if w.AccountID == "acc-alt-new" || w.AccountID == "acc-alt-lvl" || w.Floor == 4 {
			t.Fatalf("disqualified floor won: %+v", w)
		}
		wantProof := ProofHash(r.PublicSeed, r.RaffleID, w.Floor)
		if w.ProofHash != wantProof {
			t.Fatalf("winner floor %d proof=%s, want %s", w.Floor, w.ProofHash, wantProof)
		}
	}
	if !VerifyOutcome(out1) {
		t.Fatal("VerifyOutcome failed on valid outcome")
	}

	// Deterministic repeatability check.
	out2, err := Evaluate(r, candidates, 7, 1, "acc-host", now)
	if err != nil {
		t.Fatal(err)
	}
	if out1.ResultDigest != out2.ResultDigest {
		t.Fatalf("non-deterministic digest: %s vs %s", out1.ResultDigest, out2.ResultDigest)
	}

	// Negative control: tampering any winner must fail verification!
	tampered := out1
	tampered.Winners = append([]api.RaffleWinner(nil), out1.Winners...)
	tampered.Winners[0].Floor = 999
	if VerifyOutcome(tampered) {
		t.Fatal("VerifyOutcome accepted tampered winner floor")
	}
}

func TestEvaluateTailNumberMode(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	old := now - 20*24*int64(time.Hour/time.Millisecond)
	r := api.FloorRaffle{
		RaffleID:        "raf-tail",
		DrawMode:        api.DrawModeTailNumber,
		TailNumbers:     []int{8, 66},
		WinnerCount:     5,
		DedupeByAccount: true,
		PublicSeed:      "tail-seed",
	}
	candidates := []api.FloorCandidate{
		{Floor: 8, CommentID: "c8", AccountID: "a1", UID: 1, AccountCreatedAt: old, UserLevel: 2},
		{Floor: 15, CommentID: "c15", AccountID: "a2", UID: 2, AccountCreatedAt: old, UserLevel: 2},
		{Floor: 18, CommentID: "c18", AccountID: "a3", UID: 3, AccountCreatedAt: old, UserLevel: 2},
		{Floor: 166, CommentID: "c166", AccountID: "a4", UID: 4, AccountCreatedAt: old, UserLevel: 2},
	}
	out, err := Evaluate(r, candidates, 7, 1, "host", now)
	if err != nil {
		t.Fatalf("Evaluate tail_number: %v", err)
	}
	if len(out.Winners) != 3 {
		t.Fatalf("got %d winners (%+v), want 3 (floors 8, 18, 166)", len(out.Winners), out.Winners)
	}
	if out.Winners[0].Floor != 8 || out.Winners[1].Floor != 18 || out.Winners[2].Floor != 166 {
		t.Fatalf("unexpected winning floors: %+v", out.Winners)
	}
	if !VerifyOutcome(out) {
		t.Fatal("VerifyOutcome failed on tail_number outcome")
	}
}
