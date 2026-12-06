// Package analytics implements deterministic A/B cover bucketing, statistical CTR
// evaluation, period-over-period KPI ledger math, retention funnel calculations,
// and anonymous audience demographic aggregation.
package analytics

import (
	"hash/fnv"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

// AssignExperimentVariant maps (experimentID, viewerKey) deterministically via FNV-1a
// into an even 50/50 split returning api.VariantA or api.VariantB.
func AssignExperimentVariant(experimentID, viewerKey string) string {
	h := fnv.New64a()
	// hash.Hash64.Write never returns an error.
	_, _ = h.Write([]byte(strings.TrimSpace(experimentID)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.TrimSpace(viewerKey)))
	if h.Sum64()%2 == 0 {
		return api.VariantA
	}
	return api.VariantB
}

// ExperimentOutcome captures CTR, two-proportion z-score, confidence, and selected winner.
type ExperimentOutcome struct {
	Winner     string
	CTRA       float64
	CTRB       float64
	ZScore     float64
	Confidence float64
}

// EvaluateExperiment computes CTR for variants A and B, calculates a two-proportion
// z-test statistic and two-sided confidence level, and chooses the leading winner.
func EvaluateExperiment(exposuresA, clicksA, exposuresB, clicksB int64) ExperimentOutcome {
	var ctrA, ctrB float64
	if exposuresA > 0 {
		ctrA = float64(clicksA) / float64(exposuresA)
	}
	if exposuresB > 0 {
		ctrB = float64(clicksB) / float64(exposuresB)
	}
	var zScore, confidence float64
	if exposuresA > 0 && exposuresB > 0 {
		pooled := float64(clicksA+clicksB) / float64(exposuresA+exposuresB)
		se := math.Sqrt(pooled * (1.0 - pooled) * (1.0/float64(exposuresA) + 1.0/float64(exposuresB)))
		if se > 0 {
			zScore = (ctrA - ctrB) / se
			// Two-sided confidence = erf(|z| / sqrt(2)).
			confidence = math.Erf(math.Abs(zScore) / math.Sqrt2)
		}
	}
	winner := api.VariantTie
	switch {
	case ctrA > ctrB:
		winner = api.VariantA
	case ctrB > ctrA:
		winner = api.VariantB
	case clicksA > clicksB:
		winner = api.VariantA
	case clicksB > clicksA:
		winner = api.VariantB
	}
	return ExperimentOutcome{
		Winner:     winner,
		CTRA:       round4(ctrA),
		CTRB:       round4(ctrB),
		ZScore:     round4(zScore),
		Confidence: round4(confidence),
	}
}

// EngagementRate computes (likes + coins + favorites + reposts + comments) / max(views + reads, 1).
func EngagementRate(views, reads, likes, coins, favorites, reposts, comments int64) float64 {
	denom := views + reads
	if denom <= 0 {
		return 0
	}
	numer := likes + coins + favorites + reposts + comments
	return round4(float64(numer) / float64(denom))
}

// DateWindow returns inclusive YYYY-MM-DD UTC bounds for the current window and its
// equal-length preceding comparison window.
func DateWindow(now time.Time, days int) (curStart, curEnd, prevStart, prevEnd string) {
	if days < 1 {
		days = 7
	}
	endDay := now.UTC().Truncate(24 * time.Hour)
	startDay := endDay.AddDate(0, 0, -(days - 1))
	prevEndDay := startDay.AddDate(0, 0, -1)
	prevStartDay := prevEndDay.AddDate(0, 0, -(days - 1))
	return startDay.Format("2006-01-02"),
		endDay.Format("2006-01-02"),
		prevStartDay.Format("2006-01-02"),
		prevEndDay.Format("2006-01-02")
}

// BuildOverview fills missing days in [curStart..curEnd], computes daily net followers and
// engagement rates, sums current & previous period totals, and computes period-over-period deltaPercent.
func BuildOverview(dateRange string, days int, curStart, curEnd string, currentRows, previousRows []api.DailyMetric, authorAccountID string) api.AnalyticsOverview {
	byDate := make(map[string]api.DailyMetric, len(currentRows))
	for _, row := range currentRows {
		row.NetFollowers = row.NewFollowers - row.Unfollowers
		row.EngagementRate = EngagementRate(row.Views, row.Reads, row.Likes, row.Coins, row.Favorites, row.Reposts, row.Comments)
		byDate[row.Date] = row
	}

	startTime, err := time.Parse("2006-01-02", curStart)
	series := make([]api.DailyMetric, 0, days)
	if err == nil && days > 0 {
		for i := range days {
			d := startTime.AddDate(0, 0, i).Format("2006-01-02")
			if row, ok := byDate[d]; ok {
				series = append(series, row)
			} else {
				series = append(series, api.DailyMetric{
					Date:            d,
					AuthorAccountID: authorAccountID,
				})
			}
		}
	} else {
		dates := make([]string, 0, len(byDate))
		for d := range byDate {
			dates = append(dates, d)
		}
		sort.Strings(dates)
		for _, d := range dates {
			series = append(series, byDate[d])
		}
	}

	curTotals := sumMetrics(series)
	prevTotals := sumMetrics(previousRows)

	return api.AnalyticsOverview{
		Range:          dateRange,
		Days:           days,
		StartDate:      curStart,
		EndDate:        curEnd,
		Series:         series,
		Totals:         curTotals,
		PreviousTotals: prevTotals,
		DeltaPercent: api.MetricDelta{
			NewFollowers:   percentDeltaInt(curTotals.NewFollowers, prevTotals.NewFollowers),
			Unfollowers:    percentDeltaInt(curTotals.Unfollowers, prevTotals.Unfollowers),
			NetFollowers:   percentDeltaInt(curTotals.NetFollowers, prevTotals.NetFollowers),
			Impressions:    percentDeltaInt(curTotals.Impressions, prevTotals.Impressions),
			Views:          percentDeltaInt(curTotals.Views, prevTotals.Views),
			Reads:          percentDeltaInt(curTotals.Reads, prevTotals.Reads),
			Likes:          percentDeltaInt(curTotals.Likes, prevTotals.Likes),
			Coins:          percentDeltaInt(curTotals.Coins, prevTotals.Coins),
			Favorites:      percentDeltaInt(curTotals.Favorites, prevTotals.Favorites),
			Reposts:        percentDeltaInt(curTotals.Reposts, prevTotals.Reposts),
			Comments:       percentDeltaInt(curTotals.Comments, prevTotals.Comments),
			EngagementRate: percentDeltaFloat(curTotals.EngagementRate, prevTotals.EngagementRate),
		},
	}
}

func sumMetrics(rows []api.DailyMetric) api.MetricTotals {
	var t api.MetricTotals
	for _, r := range rows {
		t.NewFollowers += r.NewFollowers
		t.Unfollowers += r.Unfollowers
		t.Impressions += r.Impressions
		t.Views += r.Views
		t.Reads += r.Reads
		t.Likes += r.Likes
		t.Coins += r.Coins
		t.Favorites += r.Favorites
		t.Reposts += r.Reposts
		t.Comments += r.Comments
	}
	t.NetFollowers = t.NewFollowers - t.Unfollowers
	t.EngagementRate = EngagementRate(t.Views, t.Reads, t.Likes, t.Coins, t.Favorites, t.Reposts, t.Comments)
	return t
}

func percentDeltaInt(cur, prev int64) float64 {
	return percentDeltaFloat(float64(cur), float64(prev))
}

func percentDeltaFloat(cur, prev float64) float64 {
	if prev == 0 {
		if cur == 0 {
			return 0
		}
		if cur > 0 {
			return 100
		}
		return -100
	}
	return round2(((cur - prev) / math.Abs(prev)) * 100.0)
}

// BuildFunnelSummary turns raw funnel counters into CTR, 0..100% retention curve,
// average completion rate, and traffic source attribution.
func BuildFunnelSummary(raw api.WorkFunnel) api.WorkFunnelSummary {
	var ctr float64
	if raw.Impressions > 0 {
		ctr = round4(float64(raw.Clicks) / float64(raw.Impressions))
	}

	// Standard 11 decile buckets (0, 10, ..., 100).
	percents := []int{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
	var baseViewers int64
	if raw.BucketCounts != nil {
		baseViewers = raw.BucketCounts[0]
		for _, v := range raw.BucketCounts {
			if v > baseViewers {
				baseViewers = v
			}
		}
	}
	if baseViewers <= 0 && raw.Clicks > 0 {
		baseViewers = raw.Clicks
	}

	buckets := make([]api.RetentionBucket, 0, len(percents))
	var rateSum float64
	var nonZeroBuckets int
	for _, p := range percents {
		var viewers int64
		if raw.BucketCounts != nil {
			viewers = raw.BucketCounts[p]
		}
		var rate float64
		if baseViewers > 0 && viewers > 0 {
			rate = float64(viewers) / float64(baseViewers)
			if rate > 1 {
				rate = 1
			}
			rate = round4(rate)
			rateSum += rate
			nonZeroBuckets++
		}
		buckets = append(buckets, api.RetentionBucket{
			Percent: p,
			Viewers: viewers,
			Rate:    rate,
		})
	}

	var avgCompletion float64
	if baseViewers > 0 && nonZeroBuckets > 0 {
		avgCompletion = round4(rateSum / float64(len(percents)))
	}

	return api.WorkFunnelSummary{
		WorkKind:          raw.WorkKind,
		WorkRef:           raw.WorkRef,
		Impressions:       raw.Impressions,
		Clicks:            raw.Clicks,
		CTR:               ctr,
		Buckets:           buckets,
		AvgCompletionRate: avgCompletion,
		Sources:           raw.Sources,
		UpdatedAt:         raw.UpdatedAt,
	}
}

// AggregateAudience folds daily anonymous audience buckets into activeHours (24),
// device mix, newVsReturning ratio, and top interest tags (zero PII).
func AggregateAudience(dateRange string, days int, startDate, endDate string, rows []api.AudienceProfileDay, topTagsLimit int) api.AudienceDemographics {
	if topTagsLimit <= 0 {
		topTagsLimit = 20
	}
	out := api.AudienceDemographics{
		Range:     dateRange,
		Days:      days,
		StartDate: startDate,
		EndDate:   endDate,
	}
	tagTotals := make(map[string]int64)
	var tagSum int64
	for _, r := range rows {
		for h := range 24 {
			out.ActiveHours[h] += r.ActiveHours[h]
		}
		out.Devices.Web += r.Devices.Web
		out.Devices.IOS += r.Devices.IOS
		out.Devices.Android += r.Devices.Android
		out.Devices.TV += r.Devices.TV
		out.Devices.Other += r.Devices.Other
		out.NewVsReturning.NewViewers += r.NewViewers
		out.NewVsReturning.ReturningViewers += r.ReturningViewers
		for tag, cnt := range r.InterestTags {
			if cnt <= 0 || strings.TrimSpace(tag) == "" {
				continue
			}
			tagTotals[tag] += cnt
			tagSum += cnt
		}
	}
	totalViewers := out.NewVsReturning.NewViewers + out.NewVsReturning.ReturningViewers
	deviceTotal := out.Devices.Web + out.Devices.IOS + out.Devices.Android + out.Devices.TV + out.Devices.Other
	out.TotalSamples = max(totalViewers, deviceTotal)
	if totalViewers > 0 {
		out.NewVsReturning.NewRatio = round4(float64(out.NewVsReturning.NewViewers) / float64(totalViewers))
		out.NewVsReturning.ReturningRatio = round4(float64(out.NewVsReturning.ReturningViewers) / float64(totalViewers))
	}

	tags := make([]api.InterestTagBucket, 0, len(tagTotals))
	for tag, cnt := range tagTotals {
		var ratio float64
		if tagSum > 0 {
			ratio = round4(float64(cnt) / float64(tagSum))
		}
		tags = append(tags, api.InterestTagBucket{
			Tag:   tag,
			Count: cnt,
			Ratio: ratio,
		})
	}
	slices.SortFunc(tags, func(a, b api.InterestTagBucket) int {
		if a.Count != b.Count {
			if a.Count > b.Count {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Tag, b.Tag)
	})
	if len(tags) > topTagsLimit {
		tags = tags[:topTagsLimit]
	}
	out.InterestTags = tags
	return out
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
