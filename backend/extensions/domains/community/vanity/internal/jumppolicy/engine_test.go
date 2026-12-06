package jumppolicy

import (
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
)

func TestEnginePatternsRangesAndVaultSkipping(t *testing.T) {
	rules := []api.SkipRule{
		{RuleID: "r-official", Kind: api.KindUID, PatternType: api.PatternRange, Start: 1, End: 999, Enabled: true},
		{RuleID: "r-custom", Kind: api.KindUID, PatternType: api.PatternRange, Start: 8889, End: 8899, Enabled: true},
		{RuleID: "r-repeat", Kind: api.KindUID, PatternType: api.PatternRepeating, MinDigits: 4, Enabled: true},
		{RuleID: "r-seq", Kind: api.KindUID, PatternType: api.PatternSequential, MinDigits: 5, Enabled: true},
		{RuleID: "r-pal", Kind: api.KindUID, PatternType: api.PatternPalindrome, MinDigits: 5, Enabled: true},
		{RuleID: "r-suffix-666", Kind: api.KindUID, PatternType: api.PatternSuffix, Suffix: "666", Enabled: true},
		{RuleID: "r-suffix-000", Kind: api.KindUID, PatternType: api.PatternSuffix, Suffix: "000", Enabled: true},
		{RuleID: "r-memorial", Kind: api.KindUID, PatternType: api.PatternMemorial, Numbers: []int64{2233, 114514}, Enabled: true},
		{RuleID: "r-disabled", Kind: api.KindUID, PatternType: api.PatternMemorial, Start: 5001, Enabled: false},
	}
	vault := []int64{1000, 1001, 4040}
	eng := NewEngine(rules, vault)

	cases := []struct {
		name      string
		candidate int64
		want      int64
	}{
		{"below 1 clamps and skips official+vault", 0, 1002},
		{"official range + adjacent vault merged O(1) jump", 1, 1002},
		{"inside official range", 555, 1002},
		{"eligible right after vault", 1002, 1002},
		{"memorial 2233 skipped", 2233, 2234},
		{"vault single 4040 skipped", 4040, 4041},
		{"disabled rule not skipped", 5001, 5001},
		{"repeating 8888 chains into custom range 8889..8899 -> 8900", 8888, 8900},
		{"repeating 66666 skipped", 66666, 66667},
		{"ascending sequential 12345 skipped", 12345, 12346},
		{"descending sequential 54321 skipped", 54321, 54322},
		{"palindrome 12321 skipped", 12321, 12322},
		{"suffix 666 skipped", 10666, 10667},
		{"suffix 000 skipped", 20000, 20001},
		{"memorial 114514 skipped", 114514, 114515},
		{"ordinary number untouched", 10427, 10427},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := eng.NextEligible(tc.candidate); got != tc.want {
				t.Fatalf("NextEligible(%d) = %d, want %d", tc.candidate, got, tc.want)
			}
		})
	}
}

func TestEngineAtomicHotReloadConcurrency(t *testing.T) {
	eng := NewEngine(nil, nil)
	if got := eng.NextEligible(8888); got != 8888 {
		t.Fatalf("before reload NextEligible(8888) = %d, want 8888", got)
	}

	// Concurrent readers while hot-reloading rules repeatedly.
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					n := eng.NextEligible(8888)
					if n != 8888 && n != 8889 {
						t.Errorf("unexpected NextEligible(8888) during concurrent swap: %d", n)
						return
					}
				}
			}
		}()
	}

	repeatRule := []api.SkipRule{{RuleID: "r1", Kind: api.KindUID, PatternType: api.PatternRepeating, MinDigits: 4, Enabled: true}}
	for i := 0; i < 200; i++ {
		if i%2 == 0 {
			eng.ReplaceSnapshot(repeatRule, nil)
		} else {
			eng.ReplaceSnapshot(nil, nil)
		}
	}
	close(stop)
	wg.Wait()

	eng.ReplaceSnapshot(repeatRule, nil)
	if got := eng.NextEligible(8888); got != 8889 {
		t.Fatalf("after hot reload NextEligible(8888) = %d, want 8889", got)
	}
}

func TestValidateRulesRejectsInvalidInputs(t *testing.T) {
	if err := ValidateRules([]api.SkipRule{{PatternType: api.PatternRange, Start: 50, End: 10, Enabled: true}}); err == nil {
		t.Fatal("expected error for inverted range")
	}
	if err := ValidateRules([]api.SkipRule{{PatternType: api.PatternSuffix, Suffix: "abc", Enabled: true}}); err == nil {
		t.Fatal("expected error for non-numeric suffix")
	}
	allDigits := make([]api.SkipRule, 10)
	for d := 0; d < 10; d++ {
		allDigits[d] = api.SkipRule{PatternType: api.PatternSuffix, Suffix: string(rune('0' + d)), Enabled: true}
	}
	if err := ValidateRules(allDigits); err == nil {
		t.Fatal("expected error when single-digit suffixes block all 0..9")
	}
}
