// Package ranking implements Wilson-weighted answer scoring, low-quality
// downvote ratio collapse detection, question hotness calculation, and
// exact deterministic largest-remainder proportional bounty splitting.
package ranking

import (
	"math"
	"math/big"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
)

const (
	// wilsonZ is the 95% confidence critical value for the Wilson score interval.
	wilsonZ = 1.96
	// acceptedScoreBoost ensures an accepted answer strictly outranks non-accepted answers.
	acceptedScoreBoost = 1_000_000.0
	// questionHotGravity matches community log-engagement time decay.
	questionHotGravity = 1.5
	// questionEpochMillis anchors recency scores to 2024-01-01T00:00:00Z.
	questionEpochMillis = int64(1704067200000)
)

// WilsonLowerBound computes the lower bound of the 95% Wilson score confidence interval.
func WilsonLowerBound(positive, total int64) float64 {
	if total <= 0 || positive <= 0 {
		return 0
	}
	if positive > total {
		positive = total
	}
	n := float64(total)
	p := float64(positive) / n
	z2 := wilsonZ * wilsonZ
	denom := 1.0 + z2/n
	center := p + z2/(2.0*n)
	margin := wilsonZ * math.Sqrt((p*(1.0-p)+z2/(4.0*n))/n)
	score := (center - margin) / denom
	if score < 0 {
		return 0
	}
	return score
}

// WeightedAnswerScore combines Wilson confidence on upvote ratio, net-vote
// volume tie-breaking, and accepted-answer pinning into a monotonic sort score.
// High-confidence positive ratios outrank noisy small-sample votes, negative-net
// answers score strictly below zero, and an accepted answer pins first.
func WeightedAnswerScore(upvotes, downvotes int64, accepted bool) float64 {
	if upvotes < 0 {
		upvotes = 0
	}
	if downvotes < 0 {
		downvotes = 0
	}
	total := upvotes + downvotes
	net := upvotes - downvotes

	var base float64
	switch {
	case total == 0:
		base = 0
	case net >= 0:
		// Combine Wilson lower bound on upvote ratio with log volume scaling so
		// 50 up / 2 down outranks 1 up / 0 down, and 10 up / 0 down outranks 5 up / 5 down.
		base = WilsonLowerBound(upvotes, total)*100.0 + math.Log1p(float64(net))*5.0
	default:
		// Negatively voted answers sort strictly below neutral (0) proportional
		// to confidence in their downvote ratio and net deficit.
		base = -(WilsonLowerBound(downvotes, total)*100.0 + math.Log1p(float64(-net))*5.0)
	}

	if accepted {
		base += acceptedScoreBoost
	}
	return math.Round(base*10000) / 10000
}

// ShouldAutoCollapse reports whether an answer meets the configured low-quality
// downvote volume and ratio threshold for automatic collapsing.
func ShouldAutoCollapse(upvotes, downvotes int64, minDownvotes int, ratio float64) bool {
	if minDownvotes < 1 {
		minDownvotes = 1
	}
	if downvotes < int64(minDownvotes) {
		return false
	}
	total := upvotes + downvotes
	if total <= 0 {
		return false
	}
	return float64(downvotes)/float64(total) >= ratio
}

// QuestionHotScore computes a bounded community hotness score combining answers,
// views, active bounty incentive, and creation timestamp.
func QuestionHotScore(answerCount, viewCount, bountyCoins, createdAtMillis int64) float64 {
	if answerCount < 0 {
		answerCount = 0
	}
	if viewCount < 0 {
		viewCount = 0
	}
	if bountyCoins < 0 {
		bountyCoins = 0
	}
	engagement := float64(answerCount)*6.0 + math.Log1p(float64(viewCount))*1.5 + math.Log1p(float64(bountyCoins))*4.0
	ageHours := float64(createdAtMillis-questionEpochMillis) / 3600000.0
	score := math.Log1p(engagement)*25.0 + ageHours/math.Pow(24.0, questionHotGravity-1.0)
	return math.Round(score*10000) / 10000
}

// SplitCandidate represents one eligible answer competing in a proportional timeout bounty split.
type SplitCandidate struct {
	AnswerID        string
	AuthorAccountID string
	AuthorUID       int64
	NetVotes        int64
	CreatedAt       int64
}

// SplitBountyProportional distributes totalCoins across eligible candidates
// (NetVotes > 0) using exact integer largest-remainder (Hamilton) allocation.
// Remainder ties are broken deterministically by earlier CreatedAt, then
// lexicographically smaller AnswerID. Every returned payout strictly satisfies
// Amount > 0 and sum(Amount) == totalCoins.
func SplitBountyProportional(totalCoins int64, candidates []SplitCandidate, settledAt int64) []api.BountyPayoutRecord {
	if totalCoins <= 0 || len(candidates) == 0 {
		return nil
	}

	eligible := make([]SplitCandidate, 0, len(candidates))
	totalVotes := new(big.Int)
	for _, c := range candidates {
		if c.NetVotes <= 0 || c.AuthorAccountID == "" {
			continue
		}
		eligible = append(eligible, c)
		totalVotes.Add(totalVotes, big.NewInt(c.NetVotes))
	}
	if len(eligible) == 0 || totalVotes.Sign() <= 0 {
		return nil
	}

	type allocation struct {
		cand      SplitCandidate
		share     int64
		remainder *big.Int
	}

	allocs := make([]allocation, len(eligible))
	bigTotalCoins := big.NewInt(totalCoins)
	var floorSum int64

	for i, c := range eligible {
		// Exact rational quota: (totalCoins * netVotes) / totalVotes
		num := new(big.Int).Mul(bigTotalCoins, big.NewInt(c.NetVotes))
		quot, rem := new(big.Int).QuoRem(num, totalVotes, new(big.Int))
		share := quot.Int64()
		floorSum += share
		allocs[i] = allocation{
			cand:      c,
			share:     share,
			remainder: rem,
		}
	}

	remaining := totalCoins - floorSum
	if remaining > 0 {
		// Sort by largest exact remainder, breaking ties by earlier CreatedAt, then AnswerID.
		order := make([]int, len(allocs))
		for i := range order {
			order[i] = i
		}
		slices.SortFunc(order, func(i, j int) int {
			a, b := allocs[i], allocs[j]
			if cmp := b.remainder.Cmp(a.remainder); cmp != 0 {
				return cmp
			}
			if a.cand.CreatedAt != b.cand.CreatedAt {
				if a.cand.CreatedAt < b.cand.CreatedAt {
					return -1
				}
				return 1
			}
			if a.cand.AnswerID < b.cand.AnswerID {
				return -1
			}
			if a.cand.AnswerID > b.cand.AnswerID {
				return 1
			}
			return 0
		})
		for k := int64(0); k < remaining; k++ {
			idx := order[int(k)%len(order)]
			allocs[idx].share++
		}
	}

	payouts := make([]api.BountyPayoutRecord, 0, len(allocs))
	for _, a := range allocs {
		if a.share <= 0 {
			continue
		}
		payouts = append(payouts, api.BountyPayoutRecord{
			AnswerID:           a.cand.AnswerID,
			RecipientAccountID: a.cand.AuthorAccountID,
			RecipientUID:       a.cand.AuthorUID,
			Amount:             a.share,
			NetVotes:           a.cand.NetVotes,
			SettledAt:          settledAt,
		})
	}

	// Deterministic payout order: highest amount first, then earlier CreatedAt (via netVotes/answerId).
	slices.SortFunc(payouts, func(a, b api.BountyPayoutRecord) int {
		if a.Amount != b.Amount {
			if a.Amount > b.Amount {
				return -1
			}
			return 1
		}
		if a.AnswerID < b.AnswerID {
			return -1
		}
		if a.AnswerID > b.AnswerID {
			return 1
		}
		return 0
	})
	return payouts
}
