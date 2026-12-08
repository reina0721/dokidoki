package ranking

import (
	"testing"
)

func TestWeightedAnswerScoreMonotonicityAndAcceptedPin(t *testing.T) {
	acceptedLow := WeightedAnswerScore(1, 0, true)
	unacceptedHigh := WeightedAnswerScore(500, 1, false)
	if acceptedLow <= unacceptedHigh {
		t.Fatalf("accepted answer (%f) must strictly outrank unaccepted high-vote answer (%f)", acceptedLow, unacceptedHigh)
	}

	// High-confidence ratio outranks noisy single upvote.
	highConf := WeightedAnswerScore(50, 2, false)
	singleUp := WeightedAnswerScore(1, 0, false)
	if highConf <= singleUp {
		t.Fatalf("expected 50u/2d (%f) > 1u/0d (%f)", highConf, singleUp)
	}

	// Pure positive beats controversial split with same net/upvotes.
	cleanPos := WeightedAnswerScore(10, 0, false)
	mixed := WeightedAnswerScore(10, 10, false)
	if cleanPos <= mixed {
		t.Fatalf("expected 10u/0d (%f) > 10u/10d (%f)", cleanPos, mixed)
	}

	// Negative net votes score strictly below neutral.
	neutral := WeightedAnswerScore(0, 0, false)
	negative := WeightedAnswerScore(1, 6, false)
	if negative >= neutral {
		t.Fatalf("expected negative answer (%f) < neutral (%f)", negative, neutral)
	}
}

func TestShouldAutoCollapseThresholds(t *testing.T) {
	if ShouldAutoCollapse(0, 4, 5, 0.65) {
		t.Fatal("should not collapse below minDownvotes")
	}
	if ShouldAutoCollapse(3, 5, 5, 0.65) { // 5/8 = 0.625 < 0.65
		t.Fatal("should not collapse below ratio threshold")
	}
	if !ShouldAutoCollapse(2, 5, 5, 0.65) { // 5/7 = 0.714 >= 0.65
		t.Fatal("expected collapse when minDownvotes and ratio both met")
	}
	if ShouldAutoCollapse(4, 5, 5, 0.65) { // 5/9 = 0.556 < 0.65 -> recovered
		t.Fatal("should recover when upvotes reduce downvote ratio")
	}
}

func TestSplitBountyProportionalLargestRemainderExactness(t *testing.T) {
	// 1. Equal votes tie-break: 10 coins across 3 answers with netVotes=1 each -> [4, 3, 3]
	// Tie broken by earlier CreatedAt, then lexicographically smaller AnswerID.
	cands1 := []SplitCandidate{
		{AnswerID: "ans-b", AuthorAccountID: "u-b", AuthorUID: 2, NetVotes: 1, CreatedAt: 2000},
		{AnswerID: "ans-c", AuthorAccountID: "u-c", AuthorUID: 3, NetVotes: 1, CreatedAt: 1000},
		{AnswerID: "ans-a", AuthorAccountID: "u-a", AuthorUID: 1, NetVotes: 1, CreatedAt: 1000},
	}
	p1 := SplitBountyProportional(10, cands1, 9000)
	if len(p1) != 3 {
		t.Fatalf("expected 3 payouts, got %+v", p1)
	}
	byAns := map[string]int64{}
	var sum int64
	for _, p := range p1 {
		if p.Amount <= 0 {
			t.Fatalf("payout must be strictly positive: %+v", p)
		}
		byAns[p.AnswerID] = p.Amount
		sum += p.Amount
	}
	if sum != 10 {
		t.Fatalf("expected sum=10, got %d", sum)
	}
	// ans-a and ans-c tied at CreatedAt=1000; ans-a < ans-c lexicographically so ans-a wins the extra coin.
	if byAns["ans-a"] != 4 || byAns["ans-c"] != 3 || byAns["ans-b"] != 3 {
		t.Fatalf("unexpected deterministic tie-break split: %+v", byAns)
	}

	// 2. Proportional largest-remainder: 100 coins across [3, 2, 1] (sum=6)
	// Exact quotas: 50.0, 33.333..., 16.666... -> floors [50, 33, 16] (sum 99), remainder 1 goes to 16.666 (largest rem 4/6 > 2/6 > 0) -> [50, 33, 17]!
	cands2 := []SplitCandidate{
		{AnswerID: "a1", AuthorAccountID: "u1", AuthorUID: 11, NetVotes: 3, CreatedAt: 100},
		{AnswerID: "a2", AuthorAccountID: "u2", AuthorUID: 12, NetVotes: 2, CreatedAt: 200},
		{AnswerID: "a3", AuthorAccountID: "u3", AuthorUID: 13, NetVotes: 1, CreatedAt: 300},
	}
	p2 := SplitBountyProportional(100, cands2, 9000)
	by2 := map[string]int64{}
	var sum2 int64
	for _, p := range p2 {
		by2[p.AnswerID] = p.Amount
		sum2 += p.Amount
	}
	if sum2 != 100 || by2["a1"] != 50 || by2["a2"] != 33 || by2["a3"] != 17 {
		t.Fatalf("expected [50, 33, 17], got %+v (sum=%d)", by2, sum2)
	}

	// 3. Fewer coins than candidates: 2 coins across [5, 3, 1] (sum=9)
	// Quotas: 10/9 (1 + 1/9), 6/9 (0 + 6/9), 2/9 (0 + 2/9) -> [1, 1, 0], omitting 0-share candidate!
	cands3 := []SplitCandidate{
		{AnswerID: "x1", AuthorAccountID: "u1", AuthorUID: 1, NetVotes: 5, CreatedAt: 100},
		{AnswerID: "x2", AuthorAccountID: "u2", AuthorUID: 2, NetVotes: 3, CreatedAt: 200},
		{AnswerID: "x3", AuthorAccountID: "u3", AuthorUID: 3, NetVotes: 1, CreatedAt: 300},
	}
	p3 := SplitBountyProportional(2, cands3, 9000)
	if len(p3) != 2 {
		t.Fatalf("expected 2 positive payouts (omitting 0-share), got %+v", p3)
	}
	by3 := map[string]int64{}
	var sum3 int64
	for _, p := range p3 {
		if p.Amount <= 0 {
			t.Fatalf("non-positive payout emitted: %+v", p)
		}
		by3[p.AnswerID] = p.Amount
		sum3 += p.Amount
	}
	if sum3 != 2 || by3["x1"] != 1 || by3["x2"] != 1 {
		t.Fatalf("expected x1=1, x2=1, got %+v", by3)
	}

	// 4. Non-positive net votes excluded completely.
	p4 := SplitBountyProportional(50, []SplitCandidate{
		{AnswerID: "z1", AuthorAccountID: "u1", NetVotes: 0, CreatedAt: 10},
		{AnswerID: "z2", AuthorAccountID: "u2", NetVotes: -3, CreatedAt: 20},
	}, 9000)
	if len(p4) != 0 {
		t.Fatalf("expected empty payout slice when no candidate has netVotes > 0, got %+v", p4)
	}
}
