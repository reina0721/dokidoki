// Package ledger implements pure, vendor-neutral domain calculation helpers
// for LV0-LV6 EXP progression, level gates, crypto-random quiz assembly and
// grading, check-in streak repair, fanclub intimacy leveling/decay, and annual
// footprint synthesis.
package ledger

import (
	"crypto/rand"
	"math/big"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/config"
)

// UTCDateString formats a UnixMilli timestamp as UTC YYYY-MM-DD.
func UTCDateString(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2006-01-02")
}

// UTCMonthString formats a UnixMilli timestamp as UTC YYYY-MM.
func UTCMonthString(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2006-01")
}

// ComputeLevel maps cumulative EXP to LV0..LV6 using dynamic thresholds.
func ComputeLevel(totalExp int64, thresholds []int64) int {
	if len(thresholds) == 0 {
		thresholds = config.Defaults().LevelThresholds
	}
	if totalExp <= 0 {
		return api.MinLevel
	}
	lvl := api.MinLevel
	for i := 1; i < len(thresholds) && i <= api.MaxLevel; i++ {
		if totalExp >= thresholds[i] {
			lvl = i
		} else {
			break
		}
	}
	return lvl
}

// NextLevelThreshold returns the EXP needed for the next level and remaining delta.
func NextLevelThreshold(totalExp int64, level int, thresholds []int64) (nextThreshold, remaining int64) {
	if len(thresholds) == 0 {
		thresholds = config.Defaults().LevelThresholds
	}
	if level >= len(thresholds)-1 || level >= api.MaxLevel {
		top := thresholds[len(thresholds)-1]
		return top, 0
	}
	if level < 0 {
		level = 0
	}
	nextThreshold = thresholds[level+1]
	if totalExp < nextThreshold {
		remaining = nextThreshold - totalExp
	}
	return nextThreshold, remaining
}

// EvaluateLevelGate checks whether currentLevel satisfies the action's required level.
func EvaluateLevelGate(currentLevel int, action string, requirements map[string]int) (allowed bool, requiredLevel int) {
	key := api.NormalizeSlug(action)
	if key == "" {
		return true, 0
	}
	req, ok := requirements[key]
	if !ok || req <= 0 {
		return true, 0
	}
	return currentLevel >= req, req
}

// SelectRandomQuestions draws up to count distinct questions using crypto/rand.
func SelectRandomQuestions(pool []api.QuizQuestion, count int) ([]api.QuizQuestion, error) {
	if len(pool) == 0 || count <= 0 {
		return nil, nil
	}
	cloned := make([]api.QuizQuestion, len(pool))
	copy(cloned, pool)
	for i := len(cloned) - 1; i > 0; i-- {
		nBig, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return nil, err
		}
		j := int(nBig.Int64())
		cloned[i], cloned[j] = cloned[j], cloned[i]
	}
	if count > len(cloned) {
		count = len(cloned)
	}
	return cloned[:count], nil
}

// GradeQuiz scores submitted answers against expected questions and pass threshold (0..100).
func GradeQuiz(questions []api.QuizQuestion, answers []api.QuizAnswerSubmission, passScore int) (correctCount, totalCount, score int, passed bool) {
	totalCount = len(questions)
	if totalCount == 0 {
		return 0, 0, 0, false
	}
	ansMap := make(map[string]int, len(answers))
	for _, a := range answers {
		id := strings.TrimSpace(a.QuestionID)
		if id != "" {
			ansMap[id] = a.SelectedIndex
		}
	}
	for _, q := range questions {
		sel, ok := ansMap[q.QuestionID]
		if ok && sel == q.CorrectIndex {
			correctCount++
		}
	}
	score = (correctCount * 100) / totalCount
	passed = score >= passScore
	return correctCount, totalCount, score, passed
}

// ParseDayKey parses a strict YYYY-MM-DD UTC date string.
func ParseDayKey(dayKey string) (time.Time, bool) {
	trimmed := strings.TrimSpace(dayKey)
	if len(trimmed) != 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

// ParseMonthKey validates a strict YYYY-MM string.
func ParseMonthKey(monthKey string) (string, bool) {
	trimmed := strings.TrimSpace(monthKey)
	if len(trimmed) != 7 {
		return "", false
	}
	if _, err := time.Parse("2006-01", trimmed); err != nil {
		return "", false
	}
	return trimmed, true
}

// ValidateRetroactiveDay verifies dayKey is strictly before today and within [1, windowDays] days ago.
func ValidateRetroactiveDay(dayKey, today string, windowDays int) bool {
	targetTime, ok1 := ParseDayKey(dayKey)
	todayTime, ok2 := ParseDayKey(today)
	if !ok1 || !ok2 {
		return false
	}
	if !targetTime.Before(todayTime) {
		return false
	}
	diffDays := int(todayTime.Sub(targetTime).Hours() / 24)
	return diffDays >= 1 && diffDays <= windowDays
}

// ComputeStreaks calculates the active current streak (ending at today or yesterday)
// and the longest consecutive check-in streak across all supplied YYYY-MM-DD keys.
func ComputeStreaks(dayKeys []string, today string) (currentStreak, longestStreak int) {
	if len(dayKeys) == 0 {
		return 0, 0
	}
	daySet := make(map[string]time.Time, len(dayKeys))
	for _, k := range dayKeys {
		if t, ok := ParseDayKey(k); ok {
			daySet[t.Format("2006-01-02")] = t
		}
	}
	if len(daySet) == 0 {
		return 0, 0
	}
	times := make([]time.Time, 0, len(daySet))
	for _, t := range daySet {
		times = append(times, t)
	}
	slices.SortFunc(times, func(a, b time.Time) int {
		if a.Before(b) {
			return -1
		}
		if a.After(b) {
			return 1
		}
		return 0
	})

	run := 1
	longestStreak = 1
	for i := 1; i < len(times); i++ {
		if int(times[i].Sub(times[i-1]).Hours()/24) == 1 {
			run++
		} else {
			run = 1
		}
		if run > longestStreak {
			longestStreak = run
		}
	}

	todayTime, ok := ParseDayKey(today)
	if !ok {
		return 0, longestStreak
	}
	cursor := todayTime
	if _, hasToday := daySet[today]; !hasToday {
		yesterday := todayTime.AddDate(0, 0, -1)
		if _, hasYesterday := daySet[yesterday.Format("2006-01-02")]; !hasYesterday {
			return 0, longestStreak
		}
		cursor = yesterday
	}
	for {
		if _, exists := daySet[cursor.Format("2006-01-02")]; !exists {
			break
		}
		currentStreak++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return currentStreak, longestStreak
}

// ComputeCheckinRewards calculates base + 7-day/30-day streak milestone EXP and coin awards.
func ComputeCheckinRewards(streak int, cfg config.Settings) (baseExp, milestoneExp, baseCoins, milestoneCoins int64) {
	baseExp = cfg.CheckinBaseExp
	baseCoins = cfg.CheckinBaseCoins
	if streak > 0 && streak%7 == 0 {
		milestoneExp += cfg.CheckinMilestone7Exp
		milestoneCoins += cfg.CheckinMilestone7Coins
	}
	if streak > 0 && streak%30 == 0 {
		milestoneExp += cfg.CheckinMilestone30Exp
		milestoneCoins += cfg.CheckinMilestone30Coins
	}
	return baseExp, milestoneExp, baseCoins, milestoneCoins
}

// ValidateMedalName verifies that a fanclub medal name is 2..6 non-control runes.
func ValidateMedalName(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n < api.MinMedalNameRunes || n > api.MaxMedalNameRunes {
		return "", false
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", false
		}
	}
	return trimmed, true
}

// FanclubLevelThreshold returns the cumulative intimacy required to reach level L (1..maxLevel).
func FanclubLevelThreshold(level int) int64 {
	if level <= api.MinFanclubLevel {
		return 0
	}
	d := int64(level - 1)
	return d*d*100 + d*200
}

// ComputeFanclubLevel maps cumulative intimacy to fanclub medal level 1..maxLevel.
func ComputeFanclubLevel(intimacy int64, maxLevel int) int {
	if maxLevel < api.MinFanclubLevel {
		maxLevel = api.MaxFanclubLevel
	}
	if intimacy <= 0 {
		return api.MinFanclubLevel
	}
	lvl := api.MinFanclubLevel
	for candidate := 2; candidate <= maxLevel; candidate++ {
		if intimacy >= FanclubLevelThreshold(candidate) {
			lvl = candidate
		} else {
			break
		}
	}
	return lvl
}

// ApplyIntimacyDecay evaluates inactivity decay for a fanclub membership without mutating storage.
// When calendar days elapsed since lastDay exceed decayAfterDays, intimacy decays by
// (elapsed - decayAfterDays) * dailyDecayAmount (clamped >= 0) and active becomes false.
func ApplyIntimacyDecay(
	intimacy int64,
	lastIntimacyDay string,
	joinedAt int64,
	today string,
	decayAfterDays int,
	dailyDecayAmount int64,
	maxLevel int,
) (effectiveIntimacy int64, effectiveLevel int, decayed int64, active bool) {
	if intimacy < 0 {
		intimacy = 0
	}
	refDay := lastIntimacyDay
	if refDay == "" && joinedAt > 0 {
		refDay = UTCDateString(joinedAt)
	}
	refTime, okRef := ParseDayKey(refDay)
	todayTime, okToday := ParseDayKey(today)
	if !okRef || !okToday {
		return intimacy, ComputeFanclubLevel(intimacy, maxLevel), 0, true
	}
	elapsed := int(todayTime.Sub(refTime).Hours() / 24)
	if elapsed <= decayAfterDays {
		return intimacy, ComputeFanclubLevel(intimacy, maxLevel), 0, true
	}
	inactiveDays := int64(elapsed - decayAfterDays)
	if dailyDecayAmount > 0 && intimacy > 0 {
		decayed = min(intimacy, inactiveDays*dailyDecayAmount)
	}
	effectiveIntimacy = intimacy - decayed
	effectiveLevel = ComputeFanclubLevel(effectiveIntimacy, maxLevel)
	return effectiveIntimacy, effectiveLevel, decayed, false
}

// ComputeDailyIntimacyGain applies the daily intimacy cap and returns the allowed addition.
func ComputeDailyIntimacyGain(currentDaily, requested, cap int64) (added, newDaily, remaining int64, capped bool) {
	if requested <= 0 {
		rem := max(cap-currentDaily, 0)
		return 0, currentDaily, rem, rem == 0
	}
	remBefore := max(cap-currentDaily, 0)
	if remBefore == 0 {
		return 0, currentDaily, 0, true
	}
	added = min(requested, remBefore)
	newDaily = currentDaily + added
	remaining = max(cap-newDaily, 0)
	capped = remaining == 0
	return added, newDaily, remaining, capped
}

// SynthesizeAnnualFootprint derives deduplicated top tags and deterministic milestone highlight keys.
func SynthesizeAnnualFootprint(
	levelReached int,
	checkinDays int,
	longestStreak int,
	coinsEarned int64,
	coinsSpent int64,
	fanclubsJoined int,
	quizzesPassed int,
	candidateTags []string,
) (topTags []string, highlights []string) {
	freq := make(map[string]int, len(candidateTags))
	for _, raw := range candidateTags {
		tag := api.NormalizeSlug(raw)
		if tag != "" {
			freq[tag]++
		}
	}
	type tagCount struct {
		tag   string
		count int
	}
	ranked := make([]tagCount, 0, len(freq))
	for t, c := range freq {
		ranked = append(ranked, tagCount{tag: t, count: c})
	}
	slices.SortFunc(ranked, func(a, b tagCount) int {
		if a.count != b.count {
			if a.count > b.count {
				return -1
			}
			return 1
		}
		return strings.Compare(a.tag, b.tag)
	})
	limit := min(len(ranked), 5)
	topTags = make([]string, 0, limit)
	for i := range limit {
		topTags = append(topTags, ranked[i].tag)
	}

	highlights = []string{}
	if levelReached >= 5 {
		highlights = append(highlights, "high_level_veteran")
	} else if levelReached >= 3 {
		highlights = append(highlights, "rising_community_member")
	}
	if longestStreak >= 30 {
		highlights = append(highlights, "streak_30_champion")
	} else if longestStreak >= 7 {
		highlights = append(highlights, "streak_7_keeper")
	}
	if checkinDays >= 100 {
		highlights = append(highlights, "checkin_centurion")
	}
	if quizzesPassed > 0 {
		highlights = append(highlights, "quiz_achiever")
	}
	if coinsSpent >= 50 {
		highlights = append(highlights, "generous_supporter")
	} else if coinsEarned > 0 {
		highlights = append(highlights, "coin_collector")
	}
	if fanclubsJoined > 0 {
		highlights = append(highlights, "loyal_fanclub_member")
	}
	return topTags, highlights
}
