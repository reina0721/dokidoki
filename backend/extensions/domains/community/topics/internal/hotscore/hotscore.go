// Package hotscore provides deterministic time-decay gravity calculations for
// individual topic work links and aggregated topic hotness rankings.
package hotscore

import "math"

const (
	DefaultGravity = 1.8
	MinGravity     = 0.1
	MaxGravity     = 5.0
)

// LinkSignal summarizes one attached work's engagement and publication timestamp
// for topic-level hotScore aggregation.
type LinkSignal struct {
	Engagement  int64
	PublishedAt int64
}

// ClampGravity normalizes gravity into [MinGravity, MaxGravity], falling back to DefaultGravity.
func ClampGravity(gravity float64) float64 {
	if math.IsNaN(gravity) || math.IsInf(gravity, 0) || gravity < MinGravity || gravity > MaxGravity {
		return DefaultGravity
	}
	return gravity
}

// WorkScore computes the time-decayed hot score for a single work link at nowMillis.
// Formula: (max(engagement, 0) + 1) / (ageHours + 2)^gravity
func WorkScore(engagement int64, publishedAtMillis, nowMillis int64, gravity float64) float64 {
	g := ClampGravity(gravity)
	ageHours := float64(nowMillis-publishedAtMillis) / 3600000.0
	if ageHours < 0 {
		ageHours = 0
	}
	raw := float64(max(0, engagement)+1) / math.Pow(ageHours+2.0, g)
	return round6(raw)
}

// TopicScore aggregates a topic's hotScore from its recent work links and total
// work count using the configured time-decay gravity.
func TopicScore(workCount int64, recentLinks []LinkSignal, lastActivityMillis, nowMillis int64, gravity float64) float64 {
	if workCount <= 0 && len(recentLinks) == 0 {
		return 0
	}
	g := ClampGravity(gravity)
	var sum float64
	for _, link := range recentLinks {
		ageHours := float64(nowMillis-link.PublishedAt) / 3600000.0
		if ageHours < 0 {
			ageHours = 0
		}
		sum += float64(max(0, link.Engagement)+1) / math.Pow(ageHours+2.0, g)
	}
	if workCount > 0 {
		ageHours := float64(nowMillis-lastActivityMillis) / 3600000.0
		if ageHours < 0 {
			ageHours = 0
		}
		sum += math.Log1p(float64(workCount)) / math.Pow(ageHours+2.0, g)
	}
	return round6(sum)
}

func round6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
