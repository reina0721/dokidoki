package store

import (
	"context"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
)

type stubRuntimeReader struct {
	raw   map[string][]byte
	found bool
}

func (r stubRuntimeReader) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	b, ok := r.raw[namespace]
	return b, 1, ok, nil
}

func TestRelationTypeNormalizationAndValidation(t *testing.T) {
	for _, tc := range []struct {
		relType, followType, want string
	}{
		{"", "", api.RelationNormal},
		{"", "normal", api.RelationNormal},
		{"", "special", api.RelationSpecial},
		{"", "whisper", api.RelationWhisper},
		{"special", "normal", api.RelationSpecial},
		{"whisper", "", api.RelationWhisper},
		{"invalid", "special", api.RelationSpecial},
		{"invalid", "invalid", api.RelationNormal},
	} {
		if got := NormalizeRelationType(tc.relType, tc.followType); got != tc.want {
			t.Errorf("NormalizeRelationType(%q, %q) = %q, want %q", tc.relType, tc.followType, got, tc.want)
		}
	}

	if _, ok := ValidateRelationType("normal"); !ok {
		t.Fatal("expected normal valid")
	}
	if _, ok := ValidateRelationType("special"); !ok {
		t.Fatal("expected special valid")
	}
	if _, ok := ValidateRelationType("whisper"); !ok {
		t.Fatal("expected whisper valid")
	}
	if _, ok := ValidateRelationType("secret"); ok {
		t.Fatal("expected secret invalid")
	}
}

func TestAliasValidationRuneLimitsAndControlChars(t *testing.T) {
	// Exactly 30 CJK runes (90 UTF-8 bytes) succeeds.
	cjk30 := strings.Repeat("友", 30)
	got, err := NormalizeAlias("  " + cjk30 + "  ")
	if err != nil || got != cjk30 {
		t.Fatalf("expected 30 CJK runes valid, got %q err=%v", got, err)
	}

	// 31 CJK runes fails.
	if _, err := NormalizeAlias(strings.Repeat("友", 31)); err != api.ErrInvalidAlias {
		t.Fatalf("expected ErrInvalidAlias for 31 runes, got %v", err)
	}

	// Empty or whitespace-only fails.
	for _, bad := range []string{"", "   ", "hello\nworld", "bad\talias", "null\x00byte"} {
		if _, err := NormalizeAlias(bad); err != api.ErrInvalidAlias {
			t.Errorf("NormalizeAlias(%q): expected ErrInvalidAlias, got %v", bad, err)
		}
	}
}

func TestRuntimePolicySchemaAndZeroTagUnmarshaling(t *testing.T) {
	spec := SchemaSpec()
	if spec.Namespace != "relationships" || spec.Owner != "domains.relationships" {
		t.Fatalf("unexpected schema header: %+v", spec)
	}
	wantKeys := []string{
		"maxFollowing",
		"maxSpecialFollowing",
		"maxWhisperFollowing",
		"peerRecommendCacheSeconds",
		"peerRecommendLimit",
	}
	if len(spec.Fields) != len(wantKeys) {
		t.Fatalf("expected %d schema fields, got %d", len(wantKeys), len(spec.Fields))
	}
	for i, k := range wantKeys {
		if spec.Fields[i].Key != k {
			t.Errorf("field[%d] key = %q, want %q", i, spec.Fields[i].Key, k)
		}
		if !spec.Fields[i].HotReload {
			t.Errorf("field %q expected HotReload=true", k)
		}
	}

	reader := stubRuntimeReader{raw: map[string][]byte{
		"relationships": []byte(`{
			"maxFollowing": 1500,
			"maxSpecialFollowing": 40,
			"maxWhisperFollowing": 80,
			"peerRecommendCacheSeconds": 120,
			"peerRecommendLimit": 15
		}`),
	}}
	got := LoadRuntimePolicy(context.Background(), reader, 2000)
	if got.MaxFollowing != 1500 ||
		got.MaxSpecialFollowing != 40 ||
		got.MaxWhisperFollowing != 80 ||
		got.PeerRecommendCacheSeconds != 120 ||
		got.PeerRecommendLimit != 15 {
		t.Fatalf("unexpected loaded runtime policy: %+v", got)
	}

	// Out-of-bounds values fall back cleanly to defaults.
	badReader := stubRuntimeReader{raw: map[string][]byte{
		"relationships": []byte(`{
			"maxFollowing": -5,
			"maxSpecialFollowing": 99999,
			"peerRecommendCacheSeconds": -1,
			"peerRecommendLimit": 500
		}`),
	}}
	clamped := LoadRuntimePolicy(context.Background(), badReader, 1234)
	if clamped.MaxFollowing != 1234 ||
		clamped.MaxSpecialFollowing != DefaultMaxSpecialFollowing ||
		clamped.PeerRecommendCacheSeconds != DefaultPeerRecommendCacheSeconds ||
		clamped.PeerRecommendLimit != DefaultPeerRecommendLimit {
		t.Fatalf("unexpected clamped runtime policy: %+v", clamped)
	}
}

func TestRankPeerCandidatesScoringMutualAndSpecialBoost(t *testing.T) {
	mutualSeeds := map[string]bool{"seed-m1": true, "seed-m2": true}
	specialSeeds := map[string]bool{"seed-s1": true}

	raw := []PeerCandidateRaw{
		// 2 normal non-mutual seeds -> score = 2 + 0 + 0 + 2/5 = 2.4
		{AccountID: "cand-normal2", SeedIDs: []string{"seed-n1", "seed-n2"}},
		// 2 seeds including 1 special -> score = 2 + 0 + 0.5 + 2/5 = 2.9
		{AccountID: "cand-special2", SeedIDs: []string{"seed-n1", "seed-s1"}},
		// 2 seeds including 2 mutual friends -> score = 2 + 3.0 + 0 + 2/5 = 5.4
		{AccountID: "cand-mutual2", SeedIDs: []string{"seed-m1", "seed-m2", "seed-m1"}}, // duplicate seed deduped
		// 3 normal seeds -> score = 3 + 0 + 0 + 3/5 = 3.6
		{AccountID: "cand-normal3", SeedIDs: []string{"seed-n1", "seed-n2", "seed-n3"}},
		// 4 seeds with 1 mutual + 1 special -> score = 4 + 1.5 + 0.5 + 4/5 = 6.8
		{AccountID: "cand-top", SeedIDs: []string{"seed-n1", "seed-n2", "seed-s1", "seed-m1"}},
	}

	ranked := RankPeerCandidates(5, mutualSeeds, specialSeeds, raw, 50)
	if len(ranked) != 5 {
		t.Fatalf("expected 5 ranked candidates, got %d", len(ranked))
	}
	wantOrder := []string{"cand-top", "cand-mutual2", "cand-normal3", "cand-special2", "cand-normal2"}
	for i, want := range wantOrder {
		if ranked[i].AccountID != want {
			t.Fatalf("rank[%d] = %s (score=%.2f), want %s", i, ranked[i].AccountID, ranked[i].Score, want)
		}
	}
	if ranked[1].CoFollowCount != 2 || ranked[1].MutualCount != 2 {
		t.Fatalf("expected deduped coFollow=2 mutual=2 for cand-mutual2, got %+v", ranked[1])
	}
	// Sample followers for cand-top must prioritize mutual first, then special, then normal, capped at 3.
	wantSamples := []string{"seed-m1", "seed-s1", "seed-n1"}
	if len(ranked[0].SampleSeedIDs) != 3 {
		t.Fatalf("expected 3 sample seeds, got %v", ranked[0].SampleSeedIDs)
	}
	for i, w := range wantSamples {
		if ranked[0].SampleSeedIDs[i] != w {
			t.Fatalf("sample[%d] = %s, want %s (all=%v)", i, ranked[0].SampleSeedIDs[i], w, ranked[0].SampleSeedIDs)
		}
	}

	// Hard cap of 50 candidates enforced even when maxCandidates > 50.
	many := make([]PeerCandidateRaw, 0, 70)
	for i := 0; i < 70; i++ {
		many = append(many, PeerCandidateRaw{
			AccountID: "cand-" + string(rune('a'+i/26)) + string(rune('a'+i%26)),
			SeedIDs:   []string{"seed-n1"},
		})
	}
	capped := RankPeerCandidates(5, nil, nil, many, 100)
	if len(capped) != MaxPeerRecommendCandidates {
		t.Fatalf("expected max %d candidates, got %d", MaxPeerRecommendCandidates, len(capped))
	}
}
