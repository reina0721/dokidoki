// Package domain provides pure, deterministic business logic for site operations:
// placement scheduling/filtering, strong ETag generation, contest weighted scoring
// and ranking, reward tier resolution, and status page uptime/health aggregation.
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

// StrongETag returns a strong quoted SHA-256 hex digest ETag (never weak W/).
func StrongETag(canonicalPayload []byte) string {
	sum := sha256.Sum256(canonicalPayload)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

// IfNoneMatchMatches evaluates RFC 9110 If-None-Match against a strong ETag.
func IfNoneMatchMatches(headerVal, etag string) bool {
	if strings.TrimSpace(headerVal) == "" || etag == "" {
		return false
	}
	for part := range strings.SplitSeq(headerVal, ",") {
		cand := strings.TrimSpace(part)
		if cand == "*" || cand == etag {
			return true
		}
	}
	return false
}

// IsPlacementActive reports whether p is enabled and active at unix millisecond timestamp now.
func IsPlacementActive(p api.Placement, now int64) bool {
	if !p.Enabled {
		return false
	}
	if p.StartAt > 0 && p.StartAt > now {
		return false
	}
	if p.EndAt > 0 && p.EndAt <= now {
		return false
	}
	return true
}

// FilterActivePlacements filters placements by active window and query criteria,
// orders by priority DESC, updatedAt DESC, id ASC, and caps popup_notice results
// to maxActivePopups when maxActivePopups > 0.
func FilterActivePlacements(all []api.Placement, now int64, kind, partitionID, locale string, maxActivePopups int) []api.Placement {
	kind = strings.TrimSpace(kind)
	partitionID = strings.TrimSpace(partitionID)
	locale = strings.TrimSpace(locale)

	matched := make([]api.Placement, 0, len(all))
	for _, p := range all {
		if !IsPlacementActive(p, now) {
			continue
		}
		if kind != "" && p.Kind != kind {
			continue
		}
		if partitionID != "" && p.PartitionID != partitionID {
			continue
		}
		if locale != "" && p.Locale != "" && !strings.EqualFold(p.Locale, locale) {
			continue
		}
		matched = append(matched, p)
	}

	slices.SortFunc(matched, func(a, b api.Placement) int {
		if a.Priority != b.Priority {
			if a.Priority > b.Priority {
				return -1
			}
			return 1
		}
		if a.UpdatedAt != b.UpdatedAt {
			if a.UpdatedAt > b.UpdatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})

	if maxActivePopups <= 0 {
		return matched
	}
	out := make([]api.Placement, 0, len(matched))
	popupCount := 0
	for _, p := range matched {
		if p.Kind == api.PlacementKindPopupNotice {
			if popupCount >= maxActivePopups {
				continue
			}
			popupCount++
		}
		out = append(out, p)
	}
	return out
}

// ComputeFinalScore computes the weighted composite contest score:
//
//	finalScore = (popularityScore*(100-judgeWeightPercent) + judgeScore*judgeWeightPercent) / 100
//
// rounded cleanly to 4 decimal places.
func ComputeFinalScore(popularityScore, judgeScore float64, judgeWeightPercent int) float64 {
	if popularityScore < 0 || math.IsNaN(popularityScore) || math.IsInf(popularityScore, 0) {
		popularityScore = 0
	}
	if judgeScore < 0 || math.IsNaN(judgeScore) || math.IsInf(judgeScore, 0) {
		judgeScore = 0
	}
	jw := judgeWeightPercent
	if jw < 0 {
		jw = 0
	}
	if jw > 100 {
		jw = 100
	}
	pw := 100 - jw
	raw := (popularityScore*float64(pw) + judgeScore*float64(jw)) / 100.0
	return math.Round(raw*10000) / 10000
}

// RankContestEntries computes FinalScore for each entry, orders deterministically by
// FinalScore DESC, JudgeScore DESC, PopularityScore DESC, SubmittedAt ASC, ID ASC,
// and assigns 1-based Rank values on a fresh slice.
func RankContestEntries(entries []api.ContestEntry, judgeWeightPercent int) []api.ContestEntry {
	ranked := make([]api.ContestEntry, len(entries))
	copy(ranked, entries)
	for i := range ranked {
		ranked[i].FinalScore = ComputeFinalScore(ranked[i].PopularityScore, ranked[i].JudgeScore, judgeWeightPercent)
	}
	slices.SortFunc(ranked, func(a, b api.ContestEntry) int {
		if a.FinalScore != b.FinalScore {
			if a.FinalScore > b.FinalScore {
				return -1
			}
			return 1
		}
		if a.JudgeScore != b.JudgeScore {
			if a.JudgeScore > b.JudgeScore {
				return -1
			}
			return 1
		}
		if a.PopularityScore != b.PopularityScore {
			if a.PopularityScore > b.PopularityScore {
				return -1
			}
			return 1
		}
		if a.SubmittedAt != b.SubmittedAt {
			if a.SubmittedAt < b.SubmittedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	for i := range ranked {
		ranked[i].Rank = i + 1
	}
	return ranked
}

// MatchRewardTier finds the reward tier covering a 1-based rank.
func MatchRewardTier(tiers []api.RewardTier, rank int) (api.RewardTier, bool) {
	if rank <= 0 {
		return api.RewardTier{}, false
	}
	for _, tier := range tiers {
		if rank >= tier.RankFrom && rank <= tier.RankTo {
			return tier, true
		}
	}
	return api.RewardTier{}, false
}

// ValidateRewardTiers checks that every tier has valid bounds and no overlapping rank ranges.
func ValidateRewardTiers(tiers []api.RewardTier) bool {
	if len(tiers) > api.MaxRewardTiers {
		return false
	}
	sorted := make([]api.RewardTier, len(tiers))
	copy(sorted, tiers)
	slices.SortFunc(sorted, func(a, b api.RewardTier) int {
		if a.RankFrom != b.RankFrom {
			if a.RankFrom < b.RankFrom {
				return -1
			}
			return 1
		}
		if a.RankTo < b.RankTo {
			return -1
		}
		if a.RankTo > b.RankTo {
			return 1
		}
		return 0
	})
	prevTo := 0
	for _, t := range sorted {
		if t.RankFrom < 1 || t.RankTo < t.RankFrom || t.Coins < 0 {
			return false
		}
		if t.RankFrom <= prevTo {
			return false
		}
		prevTo = t.RankTo
	}
	return true
}

// MatchContestTags returns the normalized deduplicated intersection between contestTags and candidateTags.
func MatchContestTags(contestTags, candidateTags []string) []string {
	if len(contestTags) == 0 || len(candidateTags) == 0 {
		return nil
	}
	allowed := make(map[string]string, len(contestTags))
	for _, t := range contestTags {
		trimmed := strings.TrimSpace(t)
		if trimmed != "" {
			allowed[strings.ToLower(trimmed)] = trimmed
		}
	}
	seen := make(map[string]bool)
	var matched []string
	for _, t := range candidateTags {
		key := strings.ToLower(strings.TrimSpace(t))
		if canon, ok := allowed[key]; ok && !seen[key] {
			seen[key] = true
			matched = append(matched, canon)
		}
	}
	return matched
}

// ClassifyHealthStatus classifies one probe execution as operational, degraded, or outage.
func ClassifyHealthStatus(probeErr error, latencyMs, degradedThresholdMs int64) string {
	if probeErr != nil {
		return api.HealthOutage
	}
	if degradedThresholdMs > 0 && latencyMs >= degradedThresholdMs {
		return api.HealthDegraded
	}
	return api.HealthOperational
}

// AggregateHealthStatus computes the worst-case health status across subsystem statuses.
func AggregateHealthStatus(statuses []string) string {
	overall := api.HealthOperational
	for _, st := range statuses {
		switch st {
		case api.HealthOutage:
			return api.HealthOutage
		case api.HealthDegraded:
			overall = api.HealthDegraded
		}
	}
	return overall
}

// ApplyActiveIncidentsToOverall escalates overall health status when unresolved incidents exist.
func ApplyActiveIncidentsToOverall(baseStatus string, activeIncidents []api.StatusIncident) string {
	status := baseStatus
	if !api.ValidHealthStatus(status) {
		status = api.HealthOperational
	}
	for _, inc := range activeIncidents {
		if inc.Status == api.IncidentStatusResolved {
			continue
		}
		switch inc.Severity {
		case api.IncidentSeverityCritical:
			return api.HealthOutage
		case api.IncidentSeverityMajor, api.IncidentSeverityMinor, api.IncidentSeverityMaintenance:
			if status == api.HealthOperational {
				status = api.HealthDegraded
			}
		}
	}
	return status
}

// ComponentSummary captures aggregated 24h health telemetry for one monitored subsystem.
type ComponentSummary struct {
	Component        string
	Status           string
	Uptime24hPercent float64
	AvgLatencyMs     float64
	LatestLatencyMs  int64
	LatestSampledAt  int64
	TotalSamples     int
	DegradedCount    int
	OutageCount      int
	RecentSamples    []api.HealthSample
}

// ComputeUptimePercent computes non-outage availability percentage rounded to 2 decimal places.
func ComputeUptimePercent(samples []api.HealthSample) float64 {
	if len(samples) == 0 {
		return 100.0
	}
	up := 0
	for _, s := range samples {
		if s.Status != api.HealthOutage {
			up++
		}
	}
	pct := (float64(up) / float64(len(samples))) * 100.0
	return math.Round(pct*100) / 100
}

// BuildComponentSummaries aggregates raw samples over a lookback window into per-component summaries.
func BuildComponentSummaries(samples []api.HealthSample, recentCap int) ([]ComponentSummary, string, int64) {
	if recentCap <= 0 {
		recentCap = api.StatusRecentSampleCap
	}
	byComp := make(map[string][]api.HealthSample, 6)
	var latestOverallAt int64
	for _, s := range samples {
		if s.SampledAt > latestOverallAt {
			latestOverallAt = s.SampledAt
		}
		byComp[s.Component] = append(byComp[s.Component], s)
	}

	components := api.MonitoredComponents()
	summaries := make([]ComponentSummary, 0, len(components))
	statuses := make([]string, 0, len(components))

	for _, comp := range components {
		list := byComp[comp]
		slices.SortFunc(list, func(a, b api.HealthSample) int {
			if a.SampledAt != b.SampledAt {
				if a.SampledAt > b.SampledAt {
					return -1
				}
				return 1
			}
			return strings.Compare(a.ID, b.ID)
		})
		summary := ComponentSummary{
			Component:        comp,
			Status:           api.HealthOperational,
			Uptime24hPercent: 100.0,
			RecentSamples:    []api.HealthSample{},
		}
		if len(list) > 0 {
			summary.Status = list[0].Status
			summary.LatestLatencyMs = list[0].LatencyMs
			summary.LatestSampledAt = list[0].SampledAt
			summary.TotalSamples = len(list)
			summary.Uptime24hPercent = ComputeUptimePercent(list)
			var latencySum int64
			for _, item := range list {
				latencySum += item.LatencyMs
				switch item.Status {
				case api.HealthDegraded:
					summary.DegradedCount++
				case api.HealthOutage:
					summary.OutageCount++
				}
			}
			summary.AvgLatencyMs = math.Round((float64(latencySum)/float64(len(list)))*100) / 100
			n := min(len(list), recentCap)
			summary.RecentSamples = list[:n]
		}
		summaries = append(summaries, summary)
		statuses = append(statuses, summary.Status)
	}

	overall := AggregateHealthStatus(statuses)
	return summaries, overall, latestOverallAt
}
