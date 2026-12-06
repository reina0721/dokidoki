package ledger

import (
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/config"
)

func TestComputeLevelAndNextThreshold(t *testing.T) {
	thresholds := config.Defaults().LevelThresholds
	cases := []struct {
		exp       int64
		wantLevel int
		wantNext  int64
		wantRem   int64
	}{
		{-5, 0, 100, 105},
		{0, 0, 100, 100},
		{99, 0, 100, 1},
		{100, 1, 300, 200},
		{299, 1, 300, 1},
		{300, 2, 1500, 1200},
		{1500, 3, 4500, 3000},
		{4500, 4, 10800, 6300},
		{10800, 5, 28800, 18000},
		{28800, 6, 28800, 0},
		{99999, 6, 28800, 0},
	}
	for _, tc := range cases {
		lvl := ComputeLevel(tc.exp, thresholds)
		if lvl != tc.wantLevel {
			t.Errorf("exp=%d: level=%d, want %d", tc.exp, lvl, tc.wantLevel)
		}
		next, rem := NextLevelThreshold(tc.exp, lvl, thresholds)
		if next != tc.wantNext || rem != tc.wantRem {
			t.Errorf("exp=%d lvl=%d: next=%d rem=%d, want %d %d", tc.exp, lvl, next, rem, tc.wantNext, tc.wantRem)
		}
	}
}

func TestEvaluateLevelGate(t *testing.T) {
	reqs := config.Defaults().ActionLevelRequirements
	if ok, req := EvaluateLevelGate(2, "danmaku_advanced", reqs); ok || req != 3 {
		t.Fatalf("LV2 should fail danmaku_advanced (req 3): ok=%v req=%d", ok, req)
	}
	if ok, req := EvaluateLevelGate(3, "danmaku_advanced", reqs); !ok || req != 3 {
		t.Fatalf("LV3 should pass danmaku_advanced (req 3): ok=%v req=%d", ok, req)
	}
	if ok, req := EvaluateLevelGate(1, "post_link", reqs); ok || req != 2 {
		t.Fatalf("LV1 should fail post_link (req 2): ok=%v req=%d", ok, req)
	}
	if ok, req := EvaluateLevelGate(3, "jury_apply", reqs); ok || req != 4 {
		t.Fatalf("LV3 should fail jury_apply (req 4): ok=%v req=%d", ok, req)
	}
	if ok, req := EvaluateLevelGate(0, "unconfigured_action", reqs); !ok || req != 0 {
		t.Fatalf("unconfigured action should pass through: ok=%v req=%d", ok, req)
	}
}

func TestSelectRandomQuestionsAndGradeQuiz(t *testing.T) {
	pool := []api.QuizQuestion{
		{QuestionID: "q1", CorrectIndex: 0},
		{QuestionID: "q2", CorrectIndex: 1},
		{QuestionID: "q3", CorrectIndex: 2},
		{QuestionID: "q4", CorrectIndex: 1},
		{QuestionID: "q5", CorrectIndex: 0},
	}
	selected, err := SelectRandomQuestions(pool, 3)
	if err != nil {
		t.Fatalf("SelectRandomQuestions failed: %v", err)
	}
	if len(selected) != 3 {
		t.Fatalf("len(selected)=%d, want 3", len(selected))
	}
	seen := map[string]bool{}
	for _, q := range selected {
		if seen[q.QuestionID] {
			t.Fatalf("duplicate question selected: %s", q.QuestionID)
		}
		seen[q.QuestionID] = true
	}

	correct, total, score, passed := GradeQuiz(pool, []api.QuizAnswerSubmission{
		{QuestionID: "q1", SelectedIndex: 0},
		{QuestionID: "q2", SelectedIndex: 1},
		{QuestionID: "q3", SelectedIndex: 2},
		{QuestionID: "q4", SelectedIndex: 0}, // wrong
		{QuestionID: "q5", SelectedIndex: 3}, // wrong
	}, 60)
	if correct != 3 || total != 5 || score != 60 || !passed {
		t.Fatalf("unexpected grading: correct=%d total=%d score=%d passed=%v", correct, total, score, passed)
	}
	_, _, scoreFail, passedFail := GradeQuiz(pool, []api.QuizAnswerSubmission{
		{QuestionID: "q1", SelectedIndex: 0},
		{QuestionID: "q2", SelectedIndex: 1},
	}, 60)
	if scoreFail != 40 || passedFail {
		t.Fatalf("expected 40%% fail, got score=%d passed=%v", scoreFail, passedFail)
	}
}

func TestStreaksAndRetroactiveRepair(t *testing.T) {
	today := "2026-12-07"
	// Checked in Dec 3, Dec 4, (missed Dec 5), Dec 6, Dec 7 -> current=2, longest=2.
	days := []string{"2026-12-03", "2026-12-04", "2026-12-06", "2026-12-07"}
	cur, longest := ComputeStreaks(days, today)
	if cur != 2 || longest != 2 {
		t.Fatalf("before repair: cur=%d longest=%d, want 2 2", cur, longest)
	}

	// Retroactive validation: Dec 5 is 2 days ago (valid within 7-day window); today and 8 days ago invalid.
	if !ValidateRetroactiveDay("2026-12-05", today, 7) {
		t.Fatal("2026-12-05 should be valid within 7-day window")
	}
	if ValidateRetroactiveDay("2026-12-07", today, 7) {
		t.Fatal("today should not be valid for retroactive check-in")
	}
	if ValidateRetroactiveDay("2026-11-29", today, 7) {
		t.Fatal("8 days ago should not be valid for 7-day retroactive window")
	}

	// Repair Dec 5 -> streak bridges cleanly to 5!
	repaired := append(days, "2026-12-05")
	curAfter, longestAfter := ComputeStreaks(repaired, today)
	if curAfter != 5 || longestAfter != 5 {
		t.Fatalf("after repair: cur=%d longest=%d, want 5 5", curAfter, longestAfter)
	}

	// Milestone rewards at 7-day and 30-day marks.
	cfg := config.Defaults()
	_, mExp7, _, mCoins7 := ComputeCheckinRewards(7, cfg)
	if mExp7 != cfg.CheckinMilestone7Exp || mCoins7 != cfg.CheckinMilestone7Coins {
		t.Fatalf("day 7 milestone mismatch: exp=%d coins=%d", mExp7, mCoins7)
	}
	_, mExp30, _, mCoins30 := ComputeCheckinRewards(30, cfg)
	if mExp30 != cfg.CheckinMilestone30Exp || mCoins30 != cfg.CheckinMilestone30Coins {
		t.Fatalf("day 30 milestone mismatch: exp=%d coins=%d", mExp30, mCoins30)
	}
}

func TestFanclubMedalValidationLevelingCapAndDecay(t *testing.T) {
	if _, ok := ValidateMedalName("A"); ok {
		t.Fatal("1-rune medal name must be rejected")
	}
	if _, ok := ValidateMedalName("TooLongMedal"); ok {
		t.Fatal("12-rune medal name must be rejected")
	}
	if name, ok := ValidateMedalName("Star"); !ok || name != "Star" {
		t.Fatalf("expected valid 4-rune medal, got %q %v", name, ok)
	}
	if name, ok := ValidateMedalName("星辰护卫"); !ok || name != "星辰护卫" {
		t.Fatalf("expected valid 4-CJK-rune medal, got %q %v", name, ok)
	}

	if lvl := ComputeFanclubLevel(0, 30); lvl != 1 {
		t.Fatalf("0 intimacy -> lvl %d, want 1", lvl)
	}
	if lvl := ComputeFanclubLevel(300, 30); lvl != 2 {
		t.Fatalf("300 intimacy -> lvl %d, want 2", lvl)
	}
	if lvl := ComputeFanclubLevel(1_000_000, 30); lvl != 30 {
		t.Fatalf("huge intimacy -> lvl %d, want 30", lvl)
	}

	// Daily intimacy cap enforcement.
	added, newDaily, rem, capped := ComputeDailyIntimacyGain(1200, 500, 1500)
	if added != 300 || newDaily != 1500 || rem != 0 || !capped {
		t.Fatalf("daily cap mismatch: added=%d newDaily=%d rem=%d capped=%v", added, newDaily, rem, capped)
	}

	// Inactivity decay: 10 days inactive with 7-day grace -> 3 days * 100 decay = 300, active=false.
	effInt, effLvl, decayed, active := ApplyIntimacyDecay(1000, "2026-11-27", 0, "2026-12-07", 7, 100, 30)
	if decayed != 300 || effInt != 700 || effLvl != 2 || active {
		t.Fatalf("decay mismatch: effInt=%d effLvl=%d decayed=%d active=%v", effInt, effLvl, decayed, active)
	}
	// Within grace period (5 days) -> zero decay, active=true.
	effInt2, effLvl2, decayed2, active2 := ApplyIntimacyDecay(1000, "2026-12-02", 0, "2026-12-07", 7, 100, 30)
	if decayed2 != 0 || effInt2 != 1000 || effLvl2 != 3 || !active2 {
		t.Fatalf("within grace mismatch: effInt=%d effLvl=%d decayed=%d active=%v", effInt2, effLvl2, decayed2, active2)
	}
}

func TestSynthesizeAnnualFootprint(t *testing.T) {
	tags, highlights := SynthesizeAnnualFootprint(
		5, 120, 35, 200, 80, 3, 2,
		[]string{"anime", "tech", "anime", "music", "tech", "anime", "gaming", "art", "vlog"},
	)
	if !slices.Equal(tags, []string{"anime", "tech", "art", "gaming", "music"}) {
		t.Fatalf("unexpected topTags: %v", tags)
	}
	for _, want := range []string{"high_level_veteran", "streak_30_champion", "checkin_centurion", "quiz_achiever", "generous_supporter", "loyal_fanclub_member"} {
		if !slices.Contains(highlights, want) {
			t.Fatalf("missing highlight %q in %v", want, highlights)
		}
	}
}
