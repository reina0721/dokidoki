// Package raffle implements the deterministic, independently verifiable
// comment floor raffle ("踩楼抽奖") draw engine with anti-alt account filtering.
package raffle

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
)

const (
	VerificationAlgorithm = "SHA-256(seed:raffleId:floor)"
	millisPerDay          = int64(24 * time.Hour / time.Millisecond)
)

// ProofHash computes the deterministic SHA-256 verification digest for a single comment floor.
func ProofHash(seed, raffleID string, floor int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%d", seed, raffleID, floor)))
	return hex.EncodeToString(sum[:])
}

// ComputeResultDigest computes a single tamper-evident SHA-256 summary over the ordered winner list.
func ComputeResultDigest(seed, raffleID string, winners []api.RaffleWinner) string {
	var b strings.Builder
	b.WriteString(seed)
	b.WriteByte(':')
	b.WriteString(raffleID)
	for _, w := range winners {
		b.WriteByte('|')
		b.WriteString(strconv.Itoa(w.Rank))
		b.WriteByte(':')
		b.WriteString(strconv.FormatInt(w.Floor, 10))
		b.WriteByte(':')
		b.WriteString(w.AccountID)
		b.WriteByte(':')
		b.WriteString(w.ProofHash)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// VerifyOutcome recomputes every winner's floor proof and the overall digest.
func VerifyOutcome(outcome api.FloorRaffleOutcome) bool {
	if outcome.RaffleID == "" || outcome.EffectiveSeed == "" {
		return false
	}
	for _, w := range outcome.Winners {
		if ProofHash(outcome.EffectiveSeed, outcome.RaffleID, w.Floor) != w.ProofHash {
			return false
		}
	}
	return ComputeResultDigest(outcome.EffectiveSeed, outcome.RaffleID, outcome.Winners) == outcome.ResultDigest
}

// Evaluate filters alt accounts, deduplicates participants, and deterministically selects winners.
func Evaluate(
	r api.FloorRaffle,
	candidates []api.FloorCandidate,
	globalMinAgeDays int,
	globalMinLevel int,
	actorAccountID string,
	now int64,
) (api.FloorRaffleOutcome, error) {
	if !api.ValidDrawMode(r.DrawMode) || r.RaffleID == "" {
		return api.FloorRaffleOutcome{}, api.ErrInvalidInput
	}
	effectiveMinAge := max(r.MinAccountAgeDays, globalMinAgeDays)
	effectiveMinLevel := max(r.MinLevel, globalMinLevel)
	effectiveSeed := strings.TrimSpace(r.PublicSeed)
	if effectiveSeed == "" {
		effectiveSeed = fmt.Sprintf("%s:%d", r.RaffleID, r.DrawAt)
	}

	// Sort all candidates by floor ascending first so per-account dedupe keeps earliest floor.
	sorted := slices.Clone(candidates)
	slices.SortFunc(sorted, func(a, b api.FloorCandidate) int {
		if a.Floor < b.Floor {
			return -1
		}
		if a.Floor > b.Floor {
			return 1
		}
		return strings.Compare(a.CommentID, b.CommentID)
	})

	minAgeMillis := int64(effectiveMinAge) * millisPerDay
	seenAccounts := make(map[string]bool, len(sorted))
	seenFloors := make(map[int64]bool, len(sorted))
	eligible := make([]api.FloorCandidate, 0, len(sorted))
	filteredAlt := 0

	for _, c := range sorted {
		if c.Deleted || c.Floor < 1 || strings.TrimSpace(c.AccountID) == "" {
			continue
		}
		if seenFloors[c.Floor] {
			continue
		}
		seenFloors[c.Floor] = true

		// Anti-alt filtering: enforce minimum account age and user level.
		if effectiveMinAge > 0 {
			if c.AccountCreatedAt <= 0 || now-c.AccountCreatedAt < minAgeMillis {
				filteredAlt++
				continue
			}
		}
		if effectiveMinLevel > 0 && c.UserLevel < effectiveMinLevel {
			filteredAlt++
			continue
		}
		if r.DedupeByAccount {
			if seenAccounts[c.AccountID] {
				continue
			}
			seenAccounts[c.AccountID] = true
		}
		eligible = append(eligible, c)
	}

	type scored struct {
		cand  api.FloorCandidate
		proof string
	}

	var picked []scored
	switch r.DrawMode {
	case api.DrawModeTailNumber:
		if len(r.TailNumbers) == 0 {
			return api.FloorRaffleOutcome{}, api.ErrInvalidInput
		}
		for _, c := range eligible {
			if matchesAnyTail(c.Floor, r.TailNumbers) {
				picked = append(picked, scored{
					cand:  c,
					proof: ProofHash(effectiveSeed, r.RaffleID, c.Floor),
				})
			}
		}
		if r.WinnerCount > 0 && len(picked) > r.WinnerCount {
			picked = picked[:r.WinnerCount]
		}
	case api.DrawModeVerifiableRandom:
		if r.WinnerCount < 1 {
			return api.FloorRaffleOutcome{}, api.ErrInvalidInput
		}
		scoredAll := make([]scored, 0, len(eligible))
		for _, c := range eligible {
			scoredAll = append(scoredAll, scored{
				cand:  c,
				proof: ProofHash(effectiveSeed, r.RaffleID, c.Floor),
			})
		}
		slices.SortFunc(scoredAll, func(a, b scored) int {
			if cmp := strings.Compare(a.proof, b.proof); cmp != 0 {
				return cmp
			}
			if a.cand.Floor < b.cand.Floor {
				return -1
			}
			if a.cand.Floor > b.cand.Floor {
				return 1
			}
			return 0
		})
		limit := min(r.WinnerCount, len(scoredAll))
		picked = scoredAll[:limit]
	}

	if len(eligible) == 0 {
		return api.FloorRaffleOutcome{}, api.ErrNoEligibleEntries
	}

	winners := make([]api.RaffleWinner, 0, len(picked))
	for i, s := range picked {
		winners = append(winners, api.RaffleWinner{
			Rank:      i + 1,
			Floor:     s.cand.Floor,
			CommentID: s.cand.CommentID,
			AccountID: s.cand.AccountID,
			UID:       s.cand.UID,
			ProofHash: s.proof,
		})
	}

	return api.FloorRaffleOutcome{
		RaffleID:              r.RaffleID,
		DrawMode:              r.DrawMode,
		PublicSeed:            r.PublicSeed,
		EffectiveSeed:         effectiveSeed,
		VerificationAlgorithm: VerificationAlgorithm,
		ResultDigest:          ComputeResultDigest(effectiveSeed, r.RaffleID, winners),
		TotalCandidates:       len(candidates),
		EligibleCandidates:    len(eligible),
		FilteredAltCount:      filteredAlt,
		Winners:               winners,
		DrawnByAccountID:      actorAccountID,
		DrawnAt:               now,
	}, nil
}

func matchesAnyTail(floor int64, tails []int) bool {
	for _, tail := range tails {
		if tail < 0 {
			continue
		}
		t := int64(tail)
		mod := int64(10)
		for tmp := t; tmp >= 10; tmp /= 10 {
			mod *= 10
		}
		if floor >= t && floor%mod == t {
			return true
		}
	}
	return false
}
