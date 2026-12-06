// Package hotboard implements anti-spam actor deduplication, exponential time-decay
// hot-search scoring, and editorial pin/block/boost board curation.
package hotboard

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
)

const millisPerHour = int64(time.Hour / time.Millisecond)

// TruncateHourUTC returns the UTC hour-bucket start timestamp in Unix milliseconds.
func TruncateHourUTC(millis int64) int64 {
	return time.UnixMilli(millis).UTC().Truncate(time.Hour).UnixMilli()
}

// ActorKey computes a privacy-preserving anti-spam deduplication key:
// authenticated users use "acct:<accountId>"; anonymous peers use a SHA-256 hash
// of the normalized peer IP address.
func ActorKey(accountID, remoteAddr string) string {
	if id := strings.TrimSpace(accountID); id != "" {
		return "acct:" + id
	}
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSpace(host)
	if host == "" {
		host = "unknown"
	}
	sum := sha256.Sum256([]byte("search-hot-ip:" + host))
	return "ip:" + hex.EncodeToString(sum[:16])
}

// ComputeBoard aggregates hourly search events with per-(bucketHour, normalizedQuery, actorKey)
// anti-spam deduplication, exponential time-decay weighting, and editorial pin/block/boost rules.
func ComputeBoard(
	events []api.HotEvent,
	existing []api.HotTerm,
	nowMillis int64,
	halfLifeHours float64,
	maxTerms int,
) []api.HotTerm {
	if halfLifeHours <= 0 {
		halfLifeHours = 12.0
	}
	if maxTerms <= 0 {
		maxTerms = 200
	}

	type dedupeKey struct {
		bucket int64
		norm   string
		actor  string
	}
	type agg struct {
		display    string
		displayAt  int64
		score      float64
		actorsSeen map[string]bool
	}

	seenEvents := make(map[dedupeKey]bool, len(events))
	byTerm := make(map[string]*agg)

	for _, ev := range events {
		norm := ev.NormalizedQuery
		if norm == "" {
			norm = textnorm.Normalize(ev.Query)
		}
		actor := strings.TrimSpace(ev.ActorKey)
		if norm == "" || actor == "" {
			continue
		}
		bucket := ev.BucketHour
		if bucket <= 0 {
			bucket = TruncateHourUTC(ev.CreatedAt)
		}
		dk := dedupeKey{bucket: bucket, norm: norm, actor: actor}
		if seenEvents[dk] {
			continue
		}
		seenEvents[dk] = true

		ageHours := float64(nowMillis-bucket) / float64(millisPerHour)
		if ageHours < 0 {
			ageHours = 0
		}
		weight := math.Pow(0.5, ageHours/halfLifeHours)

		entry, ok := byTerm[norm]
		if !ok {
			entry = &agg{actorsSeen: map[string]bool{}}
			byTerm[norm] = entry
		}
		entry.score += weight
		entry.actorsSeen[actor] = true
		disp := strings.TrimSpace(ev.Query)
		if disp != "" && (entry.display == "" || ev.CreatedAt >= entry.displayAt) {
			entry.display = disp
			entry.displayAt = ev.CreatedAt
		}
	}

	existingByNorm := make(map[string]api.HotTerm, len(existing))
	for _, cur := range existing {
		norm := cur.NormalizedQuery
		if norm == "" {
			norm = textnorm.Normalize(cur.DisplayQuery)
		}
		if norm == "" {
			continue
		}
		existingByNorm[norm] = cur
	}

	merged := make([]api.HotTerm, 0, len(byTerm)+len(existingByNorm))
	visited := make(map[string]bool, len(byTerm)+len(existingByNorm))

	for norm, a := range byTerm {
		visited[norm] = true
		display := a.display
		if display == "" {
			display = norm
		}
		term := api.HotTerm{
			NormalizedQuery: norm,
			DisplayQuery:    display,
			Score:           a.score,
			UniqueActors:    int64(len(a.actorsSeen)),
			UpdatedAt:       nowMillis,
		}
		if cur, ok := existingByNorm[norm]; ok {
			term.Pinned = cur.Pinned
			term.PinOrder = cur.PinOrder
			term.Blocked = cur.Blocked
			term.Boost = cur.Boost
			term.Score += cur.Boost
			if cur.Pinned && strings.TrimSpace(cur.DisplayQuery) != "" {
				term.DisplayQuery = strings.TrimSpace(cur.DisplayQuery)
			}
		}
		merged = append(merged, term)
	}

	// Retain curated editorial entries (pinned, blocked, or positively boosted) even without recent events.
	for norm, cur := range existingByNorm {
		if visited[norm] {
			continue
		}
		if !cur.Pinned && !cur.Blocked && cur.Boost == 0 {
			continue
		}
		display := strings.TrimSpace(cur.DisplayQuery)
		if display == "" {
			display = norm
		}
		merged = append(merged, api.HotTerm{
			NormalizedQuery: norm,
			DisplayQuery:    display,
			Score:           cur.Boost,
			UniqueActors:    0,
			Pinned:          cur.Pinned,
			PinOrder:        cur.PinOrder,
			Blocked:         cur.Blocked,
			Boost:           cur.Boost,
			UpdatedAt:       nowMillis,
		})
	}

	SortTerms(merged)

	// Cap uncurated dynamic tail while preserving all curated pinned/blocked entries.
	if len(merged) > maxTerms {
		kept := make([]api.HotTerm, 0, maxTerms)
		dynamicCount := 0
		for _, t := range merged {
			if t.Pinned || t.Blocked || t.Boost != 0 {
				kept = append(kept, t)
				continue
			}
			if dynamicCount < maxTerms {
				kept = append(kept, t)
				dynamicCount++
			}
		}
		merged = kept
		SortTerms(merged)
	}

	return merged
}

// SortTerms orders hot terms deterministically:
//  1. Active non-blocked terms before blocked terms
//  2. Pinned terms first (by PinOrder asc, then Score desc)
//  3. Remaining active terms by Score desc, UniqueActors desc, NormalizedQuery asc
func SortTerms(terms []api.HotTerm) {
	slices.SortFunc(terms, func(a, b api.HotTerm) int {
		if a.Blocked != b.Blocked {
			if !a.Blocked {
				return -1
			}
			return 1
		}
		if !a.Blocked && a.Pinned != b.Pinned {
			if a.Pinned {
				return -1
			}
			return 1
		}
		if !a.Blocked && a.Pinned && b.Pinned && a.PinOrder != b.PinOrder {
			if a.PinOrder < b.PinOrder {
				return -1
			}
			return 1
		}
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.UniqueActors != b.UniqueActors {
			if a.UniqueActors > b.UniqueActors {
				return -1
			}
			return 1
		}
		return strings.Compare(a.NormalizedQuery, b.NormalizedQuery)
	})
}

// RankVisible filters out blocked terms, sorts active terms, and caps the result at limit.
func RankVisible(terms []api.HotTerm, limit int) []api.HotTerm {
	if limit <= 0 {
		limit = 20
	}
	visible := make([]api.HotTerm, 0, len(terms))
	for _, t := range terms {
		if t.Blocked {
			continue
		}
		visible = append(visible, t)
	}
	SortTerms(visible)
	if len(visible) > limit {
		visible = visible[:limit]
	}
	return visible
}
