package engine_test

import (
	"slices"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/extensions/platform/contentfilter/internal/engine"
)

func TestEmptyRuleSetAllowsAll(t *testing.T) {
	eng := engine.New()
	d := eng.Check(t.Context(), "anything goes here 敏感词")
	if d.Action != contentfilter.ActionAllow || d.Sanitized != "anything goes here 敏感词" || len(d.MatchedWords) != 0 {
		t.Fatalf("empty engine decision = %+v", d)
	}
	// Reloading back to empty also clears previous rules.
	eng.Reload([]contentfilter.Rule{{ID: "1", Word: "bad", Action: contentfilter.ActionReject}})
	if got := eng.Check(t.Context(), "bad").Action; got != contentfilter.ActionReject {
		t.Fatalf("expected reject before clear, got %s", got)
	}
	eng.Reload(nil)
	if got := eng.Check(t.Context(), "bad").Action; got != contentfilter.ActionAllow {
		t.Fatalf("expected allow after clearing rules, got %s", got)
	}
}

func TestAllFourTiersAndHighestSeverityPrecedence(t *testing.T) {
	eng := engine.New()
	eng.Reload([]contentfilter.Rule{
		{ID: "r1", Word: "mild", Action: contentfilter.ActionMask, Category: "profanity"},
		{ID: "r2", Word: "custommask", Action: contentfilter.ActionMask, Category: "ads", Replacement: "[屏蔽]"},
		{ID: "r3", Word: "reviewme", Action: contentfilter.ActionPostThenReview, Category: "politics"},
		{ID: "r4", Word: "quietban", Action: contentfilter.ActionSilentQueue, Category: "spam"},
		{ID: "r5", Word: "hardban", Action: contentfilter.ActionReject, Category: "illegal"},
	})

	cases := []struct {
		name          string
		input         string
		wantAction    contentfilter.Action
		wantSanitized string
		wantWord      string
		wantCat       string
	}{
		{
			name:          "allow clean text",
			input:         "welcome to dokidoki community",
			wantAction:    contentfilter.ActionAllow,
			wantSanitized: "welcome to dokidoki community",
		},
		{
			name:          "tier 1 mask default replacement",
			input:         "that was MILD behavior",
			wantAction:    contentfilter.ActionMask,
			wantSanitized: "that was *** behavior",
			wantWord:      "mild",
			wantCat:       "profanity",
		},
		{
			name:          "tier 1 mask custom replacement",
			input:         "buy custommask today",
			wantAction:    contentfilter.ActionMask,
			wantSanitized: "buy [屏蔽] today",
			wantWord:      "custommask",
			wantCat:       "ads",
		},
		{
			name:          "tier 2 post_then_review",
			input:         "please reviewme soon",
			wantAction:    contentfilter.ActionPostThenReview,
			wantSanitized: "please reviewme soon",
			wantWord:      "reviewme",
			wantCat:       "politics",
		},
		{
			name:          "tier 3 silent_queue beats post_then_review and mask",
			input:         "mild reviewme quietban",
			wantAction:    contentfilter.ActionSilentQueue,
			wantSanitized: "*** reviewme quietban",
			wantWord:      "quietban",
			wantCat:       "spam",
		},
		{
			name:          "tier 4 reject beats everything",
			input:         "mild reviewme quietban hardban",
			wantAction:    contentfilter.ActionReject,
			wantSanitized: "*** reviewme quietban hardban",
			wantWord:      "hardban",
			wantCat:       "illegal",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := eng.Check(t.Context(), tc.input)
			if got.Action != tc.wantAction {
				t.Fatalf("Action = %q, want %q (decision=%+v)", got.Action, tc.wantAction, got)
			}
			if got.Sanitized != tc.wantSanitized {
				t.Fatalf("Sanitized = %q, want %q", got.Sanitized, tc.wantSanitized)
			}
			if tc.wantWord != "" && !slices.Contains(got.MatchedWords, tc.wantWord) {
				t.Fatalf("MatchedWords = %v, missing %q", got.MatchedWords, tc.wantWord)
			}
			if tc.wantCat != "" && !slices.Contains(got.Categories, tc.wantCat) {
				t.Fatalf("Categories = %v, missing %q", got.Categories, tc.wantCat)
			}
		})
	}
}

func TestVariantEvasionSeparatorsFullWidthAndTraditionalChinese(t *testing.T) {
	eng := engine.New()
	eng.Reload([]contentfilter.Rule{
		{ID: "c1", Word: "敏感词", Action: contentfilter.ActionMask, Category: "abuse"},
		{ID: "c2", Word: "abc", Action: contentfilter.ActionMask, Category: "spam"},
		{ID: "c3", Word: "违禁品", Action: contentfilter.ActionReject, Category: "illegal"},
	})

	// 1. Punctuation + zero-width space + whitespace separators inside CJK word.
	d1 := eng.Check(t.Context(), "这是 敏.感\u200b词 测试")
	if d1.Action != contentfilter.ActionMask || d1.Sanitized != "这是 *** 测试" {
		t.Fatalf("separator evasion = %+v", d1)
	}

	// 2. Full-width Latin uppercase letters (NFKC + lowercase).
	d2 := eng.Check(t.Context(), "测试 Ａ-Ｂ_Ｃ 结束")
	if d2.Action != contentfilter.ActionMask || d2.Sanitized != "测试 *** 结束" {
		t.Fatalf("full-width evasion = %+v", d2)
	}

	// 3. Traditional Chinese variant ("敏感詞" -> "敏感词", "違禁品" -> "违禁品").
	d3 := eng.Check(t.Context(), "包含 敏·感·詞 內容")
	if d3.Action != contentfilter.ActionMask || d3.Sanitized != "包含 *** 內容" {
		t.Fatalf("traditional Chinese mask evasion = %+v", d3)
	}

	d4 := eng.Check(t.Context(), "出售 違 禁 品")
	if d4.Action != contentfilter.ActionReject {
		t.Fatalf("traditional Chinese reject evasion = %+v", d4)
	}
}

func TestConcurrentReloadAndCheckRaceSafety(t *testing.T) {
	eng := engine.New()
	eng.Reload([]contentfilter.Rule{
		{ID: "1", Word: "alpha", Action: contentfilter.ActionMask},
	})

	var wg sync.WaitGroup
	// 16 concurrent readers
	for range 16 {
		wg.Go(func() {
			for range 200 {
				d := eng.Check(t.Context(), "hello alpha beta gamma 敏.感.词")
				if d.Action == "" {
					t.Error("empty action returned")
				}
			}
		})
	}
	// 4 concurrent reloaders swapping rule snapshots
	for i := range 4 {
		idx := i
		wg.Go(func() {
			for j := range 50 {
				if (idx+j)%3 == 0 {
					eng.Reload(nil)
				} else if (idx+j)%2 == 0 {
					eng.Reload([]contentfilter.Rule{
						{ID: "a", Word: "alpha", Action: contentfilter.ActionMask},
						{ID: "b", Word: "敏感词", Action: contentfilter.ActionReject},
					})
				} else {
					eng.Reload([]contentfilter.Rule{
						{ID: "c", Word: "beta", Action: contentfilter.ActionSilentQueue},
					})
				}
			}
		})
	}
	wg.Wait()
}
